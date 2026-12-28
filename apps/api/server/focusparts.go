package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

func (s *Server) checkFocusExport(workspace, id, dir string, c *focusconn.Check, expect sourcefile.Expect) (*sourcefile.Held, error) {
	root := filepath.Join(s.cfg.Focus.Downloads, filepath.FromSlash(dir))
	check := func(part focusconn.File) (*sourcefile.Held, error) {
		body, err := os.Open(filepath.Join(root, part.Name))
		if err != nil {
			return nil, err
		}
		defer body.Close()
		checked, err := s.chargeProducer.checkFile(workspace, id, body, expect)
		if err != nil {
			return nil, err
		}
		if checked.Result().Digest != part.SHA256 || checked.Result().Size != part.Bytes {
			checked.Wipe()
			return nil, sourceRefusal{Reasons: []string{focusDigestDiffer}}
		}
		return checked, nil
	}
	if len(c.Files) == 1 {
		return check(c.Files[0])
	}
	tmp, err := os.CreateTemp(root, ".assembly-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z, err := gzip.NewWriterLevel(tmp, gzip.NoCompression)
	if err != nil {
		return nil, err
	}
	writer := csv.NewWriter(z)
	var header []string
	seen := map[string]bool{}
	remaining := s.chargeProducer.files.Limit()
	for _, part := range c.Files {
		checked, err := check(part)
		if err != nil {
			return nil, err
		}
		remaining -= checked.Result().Expanded
		if remaining < 0 {
			checked.Wipe()
			return nil, sourceRefusal{Reasons: []string{"too_large"}}
		}
		err = checked.Commit(func(body []byte) (string, error) {
			return part.SHA256, appendFocusPart(body, writer, &header, part.Rows, seen)
		})
		if err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err = writer.Error(); err != nil {
		return nil, err
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	combined, err := s.chargeProducer.checkFile(workspace, id, tmp, expect)
	if err == nil {
		c.AssembledSHA256 = combined.Result().Digest
	}
	return combined, err
}

func appendFocusPart(body []byte, w *csv.Writer, header *[]string, rows int64, seen map[string]bool) error {
	z, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer z.Close()
	reader := csv.NewReader(z)
	fields, err := reader.Read()
	if err != nil {
		return err
	}
	if *header == nil {
		*header = fields
		if err = w.Write(fields); err != nil {
			return err
		}
	} else if !slices.Equal(*header, fields) {
		return sourceRefusal{Reasons: []string{"part_header"}}
	}
	digest := sha256.New()
	canonical := csv.NewWriter(digest)
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if err = canonical.Write(row); err != nil {
			return err
		}
		if err = w.Write(row); err != nil {
			return err
		}
		rows--
	}
	canonical.Flush()
	if err = canonical.Error(); err != nil {
		return err
	}
	key := string(digest.Sum(nil))
	if seen[key] {
		return sourceRefusal{Reasons: []string{focusconn.ReasonMultipleFiles}}
	}
	seen[key] = true
	if rows != 0 {
		return sourceRefusal{Reasons: []string{focusRowsDiffer}}
	}
	return nil
}
