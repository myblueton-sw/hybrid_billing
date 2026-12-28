import csv
import gzip
import hashlib
import io
import tempfile
from pathlib import PurePosixPath

import ijson

from .first_read import canonical, decode, require
from .first_read_sources import bucket_reader

MIB = 1 << 20
PART = 64 * MIB
TOTAL = 512 * MIB
ROWS = 2_000_000


class Unique(dict):
    def __setitem__(self, key, value):
        require(key not in self)
        super().__setitem__(key, value)


def array_items(file):
    for item in ijson.items(file, "item", map_type=Unique):
        require(isinstance(item, dict))
        yield item


def parse_part(file, size, remaining):
    head = file.read(4)
    file.seek(0)
    if head == b"PAR1":
        import pyarrow.parquet as pq

        parquet = pq.ParquetFile(file)
        meta = parquet.metadata
        charge = sum(
            meta.row_group(i).total_byte_size for i in range(meta.num_row_groups)
        )
        require(max(charge, size) <= remaining and meta.num_rows <= ROWS, "too_large")
        require(len(set(parquet.schema_arrow.names)) == len(parquet.schema_arrow.names))

        debit = [max(size, charge)]

        def batches():
            expanded = 0
            for batch in parquet.iter_batches(batch_size=256, use_threads=False):
                expanded += batch.nbytes
                require(expanded <= remaining, "too_large")
                debit[0] = max(debit[0], expanded)
                yield from batch.to_pylist()

        return batches(), debit
    require(size <= remaining, "too_large")
    while True:
        first = file.read(1)
        if not first or not first.isspace():
            break
    require(first, "partial")
    file.seek(0)
    if first == b"[":
        return array_items(file), [size]
    if first == b"{":
        return (decode(line) for line in file if line.strip()), [size]
    reader = csv.reader(
        io.TextIOWrapper(file, encoding="utf-8-sig", newline=""), strict=True
    )
    header = next(reader)
    require(header and all(header) and len(set(header)) == len(header))
    return (dict(zip(header, row, strict=True)) for row in reader if row), [size]


def inventory(worker, names, read):
    c = worker.c
    prefix = c["prefix"]
    require(
        prefix.endswith("/") and not prefix.startswith("/") and ".." not in prefix,
        "scope",
    )
    keys = [k for k in names if k != prefix]
    require(keys, "waiting")
    require(len(keys) <= 128 and len(set(keys)) == len(keys), "partial")
    for k in keys:
        require(
            k.startswith(prefix)
            and str(PurePosixPath(k)) == k
            and ".." not in k.split("/")
            and "\\" not in k,
            "scope",
        )
    manifests = [k for k in keys if k.lower().endswith("/manifest.json")]
    require(len(manifests) <= 1, "partial")
    files = sorted(set(keys) - set(manifests))
    require(
        files
        and all(
            k.lower().endswith(
                (
                    ".csv",
                    ".csv.gz",
                    ".json",
                    ".json.gz",
                    ".jsonl",
                    ".jsonl.gz",
                    ".parquet",
                )
            )
            for k in files
        ),
        "partial",
    )
    body = b""
    expected = c.get("inventory")
    sizes = {}
    if manifests:
        body = read(manifests[0], MIB)
        require(len(body) <= MIB, "too_large")
        info = decode(body)
        if worker.p == "aws":
            base = "s3://" + c["bucket"] + "/"
            require(
                info.get("executionId")
                and info.get("exportArn") == c.get("exportArn")
                and c.get("exportArn"),
                "scope",
            )
            require(all(k.startswith(base) for k in info["dataFiles"]), "scope")
            declared = [k[len(base) :] for k in info["dataFiles"]]
        elif worker.p == "azure":
            declared = [x["blobName"] for x in info["blobs"]]
            sizes = {
                x["blobName"]: x["byteCount"] for x in info["blobs"] if "byteCount" in x
            }
            require(info.get("blobCount", len(declared)) == len(declared), "partial")
        else:
            entries = info["files"]
            declared = [e["key"] for e in entries]
            expected = {e["key"]: e["sha256"] for e in entries}
        require(sorted(declared) == files, "partial")
    else:
        require(
            expected
            or (worker.p not in ("aws", "azure") and c.get("closedPrefix") is True),
            "waiting",
        )
    if expected is not None:
        require(sorted(expected) == files, "partial")
    return files, expected, sizes, hashlib.sha256(body).digest()


def stream_objects(worker, listing=None):
    from .first_read import bounded, identifier

    def scan():
        if listing:
            return listing()
        return bucket_reader(worker, require, identifier, bounded)

    names, read = scan()
    original = inventory(worker, names, read)
    keys, expected, sizes, _ = original
    worker.parts = len(keys)
    worker.manifest = bool(original[-1] != hashlib.sha256(b"").digest())
    hashes = {}
    remaining = TOTAL
    count = 0
    for key in keys:
        raw = read(key, min(remaining, PART))
        require(len(raw) <= min(remaining, PART), "too_large")
        require(key not in sizes or sizes[key] == len(raw), "partial")
        hashes[key] = hashlib.sha256(raw).hexdigest()
        for pinned in (expected, worker.c.get("inventory")):
            if pinned is not None:
                require(pinned.get(key) == hashes[key], "changed_delivery")
        with tempfile.TemporaryFile(dir=worker.root) as staged:
            source = io.BytesIO(raw)
            if raw.startswith(b"\x1f\x8b"):
                source = gzip.GzipFile(fileobj=source)
            while block := source.read(65536):
                require(staged.tell() + len(block) <= remaining, "too_large")
                staged.write(block)
            n = staged.tell()
            staged.seek(0)
            rows, charge = parse_part(staged, n, remaining)
            serialized = 0
            for row in rows:
                serialized += len(canonical(row)) + 1
                count += 1
                require(count <= ROWS and serialized <= remaining, "too_large")
                yield row
            require(serialized, "partial")
            remaining -= max(charge[0], serialized, len(raw))
            require(remaining >= 0, "too_large")
    require(count == getattr(worker, "expected_rows", count), "partial")
    names, read = scan()
    require(inventory(worker, names, read) == original, "changed_delivery")
    for k in keys:
        require(
            hashlib.sha256(read(k, PART)).hexdigest() == hashes[k], "changed_delivery"
        )
    names, read = scan()
    require(inventory(worker, names, read) == original, "changed_delivery")
    worker.expanded = TOTAL - remaining
