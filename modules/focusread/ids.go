package focusread

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const ProviderAWS = "aws"

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}$`)
	periodPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)
	exportPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	regionPattern = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$`)
	prefixPattern = regexp.MustCompile(`^[A-Za-z0-9!_.*'()/-]{0,512}$`)
	rolePattern   = regexp.MustCompile(`^arn:aws:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]{1,512}$`)
	namePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)
	broadMarkers  = []string{"root", "admin", "owner", "superuser", "full_access", "fullaccess"}
	reservedIDs   = map[string]bool{installationDir: true}
	windowsNames  = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true}
)

func CheckID(kind, id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("%s must match [a-z0-9][a-z0-9-]{2,62}", kind)
	}
	if reservedIDs[id] {
		return fmt.Errorf("%s %q is reserved", kind, id)
	}
	for _, marker := range broadMarkers {
		if strings.Contains(id, marker) {
			return fmt.Errorf("%s must not contain %q", kind, marker)
		}
	}
	return nil
}

func CheckPeriod(period string) error {
	if !periodPattern.MatchString(period) {
		return errors.New("period must be YYYY-MM")
	}
	return nil
}

func CheckExport(name string) error {
	if !exportPattern.MatchString(name) {
		return errors.New("export name must match [A-Za-z0-9_-]{1,128}")
	}
	return nil
}

func CheckBucket(name string) error {
	if !bucketPattern.MatchString(name) || strings.Contains(name, "--") {
		return errors.New("bucket must be 3 to 63 lowercase letters, digits or hyphens; dotted names are not accepted")
	}
	return nil
}

func CheckRegion(region string) error {
	if !regionPattern.MatchString(region) {
		return errors.New("region must look like us-east-1")
	}
	return nil
}

func CheckPrefix(prefix string) error {
	if !prefixPattern.MatchString(prefix) || strings.HasPrefix(prefix, "/") {
		return errors.New("prefix has an unsupported character or starts with /")
	}
	if prefix == "" {
		return nil
	}
	for _, part := range strings.Split(strings.TrimSuffix(prefix, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("prefix has an empty, . or .. segment")
		}
	}
	return nil
}

func CheckRoleARN(arn string) error {
	if !rolePattern.MatchString(arn) {
		return errors.New("role ARN must be arn:aws:iam::<12 digits>:role/<name>")
	}
	return nil
}

func SafeName(name string) bool {
	if !namePattern.MatchString(name) || strings.HasSuffix(name, ".") {
		return false
	}
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	if windowsNames[stem] {
		return false
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9' {
		return false
	}
	return true
}

func CredentialRef(workspace, connection string) string {
	sum := sha256.Sum256([]byte(workspace + "/" + connection))
	return "cred-" + hex.EncodeToString(sum[:])[:16]
}

func MaskDisplay(id string) string {
	if len(id) <= 4 {
		return strings.Repeat("*", len(id))
	}
	return strings.Repeat("*", len(id)-4) + id[len(id)-4:]
}

func LogID(key []byte, id string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	return "acct:" + hex.EncodeToString(mac.Sum(nil))[:12]
}

func Document(export, period string) string {
	return ProviderAWS + ":" + export + ":" + period
}

func documentDir(export, period string) string {
	return ProviderAWS + "_" + export + "_" + period
}

func manifestKey(prefix, export, period string) string {
	return joinKey(prefix, export, "metadata", "BILLING_PERIOD="+period, export+"-Manifest.json")
}

func dataPrefix(prefix, export, period string) string {
	return joinKey(prefix, export, "data", "BILLING_PERIOD="+period) + "/"
}

func joinKey(prefix string, parts ...string) string {
	p := strings.TrimSuffix(prefix, "/")
	if p == "" {
		return strings.Join(parts, "/")
	}
	return p + "/" + strings.Join(parts, "/")
}

func exportAccount(arn string) string {
	parts := strings.Split(arn, ":")
	if len(parts) < 6 || len(parts[4]) != 12 {
		return ""
	}
	for _, c := range parts[4] {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return parts[4]
}
