import csv
import gzip
import io
import json
from zipfile import ZipFile

from .first_read import FirstRead, canonical, require


class SampleRead(FirstRead):
    def __init__(self, config, root, rows, scenario):
        super().__init__(config, root, {"HB_FOCUS_WORKSPACE": "sample-workspace"})
        self.rows = rows
        self.scenario = scenario

    def key(self, name="TOKEN"):
        return "sample"

    def bearer(self):
        return self.key()

    def csv(self):
        file = io.StringIO()
        writer = csv.DictWriter(file, fieldnames=list(self.rows[0]))
        writer.writeheader()
        writer.writerows(self.rows)
        return file.getvalue().encode()

    def request(self, url, headers=None, **kwargs):
        if self.p == "cloudflare":
            return canonical(dict(success=True, result=self.rows))
        if self.p == "coreweave":
            return canonical(
                dict(
                    schema=dict(FocusVersion="1.0"), next_page_token="", data=self.rows
                )
            )
        if self.p in ("atlas", "redis", "pinecone"):
            if url.startswith("https://reports.invalid/") or url.endswith(
                "/cost-report/sample.json"
            ):
                if self.p != "pinecone":
                    return self.csv()
                data = io.BytesIO()
                with ZipFile(data, "w") as z:
                    z.writestr(
                        "manifest.json", canonical(dict(row_count=len(self.rows)))
                    )
                    z.writestr("part.csv", self.csv())
                return data.getvalue()
            return canonical(
                dict(
                    id="sample",
                    reportId="sample",
                    taskId="sample",
                    state={
                        "atlas": "SUCCEEDED",
                        "redis": "processing-completed",
                        "pinecone": "Completed",
                    }[self.p],
                    response=dict(resource=dict(costReportId="sample.json")),
                    invoiceId="sample",
                    period_start=self.c["start"][:10],
                    period_end=self.c["end"][:10],
                    downloadUrl="https://reports.invalid/data",
                    download_url="https://reports.invalid/data",
                    row_count=len(self.rows),
                )
            )
        if self.p in ("grafana", "ibm"):
            return self.csv()
        return canonical(self.rows)

    def fetch(self):
        if self.p in ("gcp", "snowflake", "databricks"):
            return sorted(self.rows, key=canonical)
        return super().fetch()

    def sample_listing(self):
        from hashlib import sha256

        prefix = self.c["prefix"]
        keys = [prefix + str(i) + ".json.gz" for i in range(2)]
        scale = 25001 if self.scenario == "large" else 1
        blobs = {
            key: gzip.compress(
                b"[" + b",".join([canonical(self.rows[i])] * scale) + b"]", mtime=0
            )
            for i, key in enumerate(keys)
        }
        if self.p == "aws":
            manifest = dict(
                executionId="sample",
                exportArn="sample",
                dataFiles=["s3://sample/" + k for k in keys],
            )
        elif self.p == "azure":
            manifest = dict(
                blobs=[dict(blobName=k, byteCount=len(v)) for k, v in blobs.items()]
            )
        else:
            manifest = dict(
                files=[
                    dict(key=k, sha256=sha256(v).hexdigest()) for k, v in blobs.items()
                ]
            )
        blobs[prefix + "manifest.json"] = canonical(manifest)
        if self.scenario == "partial":
            del blobs[keys[1]]

        def read(k, n):
            require(len(blobs[k]) <= n, "too_large")
            return blobs[k]

        return lambda: (list(blobs), read)
