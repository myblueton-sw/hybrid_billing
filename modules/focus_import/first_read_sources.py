import hashlib
import re
from contextlib import contextmanager

from .object_formats import csv_members, selected_parts, source_row


def export_manifest(c, check):
    from .first_read import timestamp

    name = c["awsExport"]
    check(
        isinstance(name, str) and re.fullmatch(r"[A-Za-z0-9_-]{1,128}", name), "scope"
    )
    start = timestamp(c["start"])
    check(
        start == start.replace(day=1, hour=0, minute=0, second=0, microsecond=0)
        and timestamp(c["end"])
        == start.replace(
            year=start.year + int(start.month == 12), month=start.month % 12 + 1
        ),
        "period",
    )
    prefix = c["prefix"]
    partition = prefix.rstrip("/").split("/")[-1]
    check(
        partition
        in (
            "BILLING_PERIOD=" + start.strftime("%Y-%m"),
            "billing_period=" + start.strftime("%Y-%m"),
        ),
        "scope",
    )
    tail = name + "/data/" + partition + "/"
    check(
        prefix.endswith(tail)
        and (prefix == tail or prefix.endswith("/" + tail))
        and not prefix.startswith("/")
        and ".." not in prefix
        and "//" not in prefix
        and "\\" not in prefix,
        "scope",
    )
    check(
        re.fullmatch(
            r"arn:aws:bcm-data-exports:[a-z0-9-]+:"
            + re.escape(c["account"])
            + r":export/[a-zA-Z0-9_-]{1,256}",
            c["exportArn"],
        )
        and re.fullmatch("[0-9]{12}", c["account"]),
        "scope",
    )
    return (
        prefix[: -len(tail)]
        + name
        + "/metadata/"
        + partition
        + "/"
        + name
        + "-Manifest.json"
    )


def export_listing(worker, client, check, bounded):
    from botocore.exceptions import ClientError
    from .first_read import Hold, decode

    c = worker.c
    manifest = export_manifest(c, check)

    def get(key, limit):
        try:
            response = client.get_object(Bucket=c["bucket"], Key=key)
        except ClientError as exc:
            code = exc.response.get("Error", {}).get("Code")
            if code in ("NoSuchKey", "404"):
                raise Hold("waiting" if key == manifest else "partial") from None
            if code == "AccessDenied":
                raise Hold("permission") from None
            raise
        stream = response["Body"]
        try:
            return bounded(stream, limit, response.get("ContentLength"))
        finally:
            stream.close()

    try:
        raw = get(manifest, 1 << 20)
    except Hold as failure:
        if str(failure) != "waiting":
            raise
        manifest = manifest.rsplit("/", 1)[0] + "/Manifest.json"
        raw = get(manifest, 1 << 20)
    info = decode(raw)
    check(
        isinstance(info, dict)
        and info.get("exportArn") == c["exportArn"]
        and isinstance(info.get("executionId"), str)
        and re.fullmatch(r"[A-Za-z0-9_-]{1,256}", info["executionId"]),
        "scope",
    )
    count = info["additionalInfo"]["rowCount"]
    check(
        type(count) in (str, int) and re.fullmatch("[0-9]{1,12}", str(count)), "partial"
    )
    worker.expected_rows = int(count)
    uris = info["dataFiles"]
    base = "s3://" + c["bucket"] + "/"
    check(
        isinstance(uris, list)
        and 0 < len(uris) <= 127
        and all(
            isinstance(k, str)
            and k.startswith(base + c["prefix"])
            and k.lower().endswith((".csv.gz", ".parquet"))
            for k in uris
        ),
        "scope",
    )
    names = [uri[len(base) :] for uri in uris]
    folders = {k[len(c["prefix"]) :].rpartition("/")[0] for k in names}
    check(len(folders) == 1, "scope")
    folder = folders.pop()
    if folder:
        check(
            re.fullmatch(
                r"[0-9]{4}-?[0-9]{2}-?[0-9]{2}T[0-9]{2}:?[0-9]{2}:?[0-9]{2}(?:[.][0-9]+)?Z-"
                + re.escape(info["executionId"]),
                folder,
            ),
            "scope",
        )
    marker = c["prefix"] + "Manifest.json"

    def read(key, limit):
        if key == marker:
            return raw
        check(key in names, "scope")
        return get(key, limit)

    return [*names, marker], read


@contextmanager
def storage_access(provider, check):
    from .first_read import Hold

    if provider == "oci":
        from oci import exceptions as errors

        try:
            yield
        except Hold:
            raise
        except (
            errors.ConfigFileNotFound,
            errors.ProfileNotFound,
            errors.InvalidConfig,
            errors.InvalidKeyFilePath,
            errors.InvalidPrivateKey,
            errors.MissingPrivateKeyPassphrase,
        ):
            check(False, "identity")
        except errors.ServiceError as error:
            if error.status in (401, 403):
                check(False, "identity" if error.status == 401 else "permission")
            raise
    elif provider == "aws":
        from botocore import exceptions as errors

        try:
            yield
        except Hold:
            raise
        except (
            errors.ProfileNotFound,
            errors.ConfigParseError,
            errors.NoCredentialsError,
            errors.PartialCredentialsError,
            errors.CredentialRetrievalError,
            errors.SSOTokenLoadError,
            errors.UnauthorizedSSOTokenError,
            errors.TokenRetrievalError,
        ):
            check(False, "identity")
        except errors.ClientError as error:
            code = error.response.get("Error", {}).get("Code")
            if code in {
                "ExpiredToken",
                "ExpiredTokenException",
                "InvalidAccessKeyId",
                "InvalidClientTokenId",
                "InvalidToken",
                "SignatureDoesNotMatch",
                "UnrecognizedClientException",
            }:
                check(False, "identity")
            if code in {"AccessDenied", "AccessDeniedException", "Forbidden"}:
                check(False, "permission")
            raise
    else:
        yield


def bucket_reader(worker, check, identifier, bounded):
    with storage_access(worker.p, check):
        names, read = open_bucket(worker, check, identifier, bounded)

    def guarded_read(name, limit):
        with storage_access(worker.p, check):
            return read(name, limit)

    return names, guarded_read


def open_bucket(worker, check, identifier, bounded):
    p, c = worker.p, worker.c
    bucket = identifier(c["bucket"])
    region = identifier(c["region"])
    prefix = c["prefix"]
    check(
        re.fullmatch(r"[a-z0-9-]+", region)
        and prefix.endswith("/")
        and not prefix.startswith("/")
        and ".." not in prefix,
        "scope",
    )
    if p == "azure":
        from azure.identity import ClientSecretCredential
        from azure.storage.blob import ContainerClient

        credential = ClientSecretCredential(
            tenant_id=identifier(c["tenant"]),
            client_id=identifier(c["client"]),
            client_secret=worker.key(),
        )
        client = ContainerClient(
            "https://" + identifier(c["storage"]) + ".blob.core.windows.net",
            bucket,
            credential=credential,
            connection_timeout=5,
            read_timeout=30,
        )
        listing = client.list_blobs(name_starts_with=prefix, results_per_page=129)

        def read(name, limit):
            blob = client.download_blob(name, timeout=30)
            check(blob.size <= limit, "too_large")
            return blob.readall()

        names = []
        for item in listing:
            names.append(item.name)
            check(len(names) <= 128, "partial")
        return names, read
    if p == "oci":
        import oci

        config = oci.config.from_file(profile_name=identifier(c["profile"]))
        check(config.get("tenancy") and config.get("region"), "identity")
        check(config["tenancy"] == bucket and region == config["region"], "scope")
        worker.report_tenancy = bucket
        client = oci.object_storage.ObjectStorageClient(config, timeout=(5, 30))
        page = client.list_objects("bling", bucket, prefix=prefix, limit=129).data
        check(not page.next_start_with, "partial")
        return [x.name for x in page.objects], lambda name, n: bounded(
            client.get_object("bling", bucket, name).data.raw, n
        )
    if p == "alibaba":
        import oss2

        auth = oss2.Auth(worker.key("ACCESS_ID"), worker.key("SECRET"))
        client = oss2.Bucket(
            auth, "https://oss-" + region + ".aliyuncs.com", bucket, connect_timeout=15
        )
        page = client.list_objects_v2(prefix=prefix, max_keys=129)
        check(not page.is_truncated, "partial")
        return [x.key for x in page.object_list], lambda name, n: bounded(
            client.get_object(name), n
        )
    if p == "huawei":
        from obs import ObsClient

        client = ObsClient(
            access_key_id=worker.key("ACCESS_ID"),
            secret_access_key=worker.key("SECRET"),
            server="https://obs." + region + ".myhuaweicloud.com",
            timeout=30,
        )
        response = client.listObjects(bucket, prefix=prefix, max_keys=129)
        check(response.status == 200, "permission")
        check(not response.body.is_truncated, "partial")

        def read(name, limit):
            obj = client.getObject(bucket, name, load=False)
            check(obj.status == 200, "permission")
            return bounded(obj.body.response, limit)

        return [x.key for x in response.body.contents], read
    if p == "tencent":
        from qcloud_cos import CosConfig, CosS3Client

        client = CosS3Client(
            CosConfig(
                Region=region,
                SecretId=worker.key("ACCESS_ID"),
                SecretKey=worker.key("SECRET"),
                Scheme="https",
            )
        )
        page = client.list_objects(Bucket=bucket, Prefix=prefix, MaxKeys=129)
        check(str(page.get("IsTruncated")).lower() == "false", "partial")
        return [x["Key"] for x in page.get("Contents", [])], lambda name, n: bounded(
            client.get_object(Bucket=bucket, Key=name)["Body"].get_raw_stream(), n
        )
    import boto3
    from botocore.config import Config

    options = dict(
        region_name=region,
        config=Config(
            connect_timeout=5, read_timeout=30, ignore_configured_endpoint_urls=True
        ),
    )
    if p == "aws":
        session = boto3.Session(profile_name=identifier(c["profile"]))
        identity = session.client("sts", **options).get_caller_identity()
        check(
            identity["Account"] == worker.account and identity["Arn"] == c["principal"],
            "scope",
        )
    else:
        hosts = {
            "nebius": "storage." + region + ".nebius.cloud",
            "stackit": "object.storage." + region + ".onstackit.cloud",
            "ovh": "s3." + region + ".io.cloud.ovh.net",
        }
        options["endpoint_url"] = "https://" + hosts[p]
        session = boto3.Session(
            aws_access_key_id=worker.key("ACCESS_ID"),
            aws_secret_access_key=worker.key("SECRET"),
        )
    client = session.client("s3", **options)
    if p == "aws" and "awsExport" in c:
        return export_listing(worker, client, check, bounded)
    page = client.list_objects_v2(
        Bucket=bucket, Prefix=prefix, MaxKeys=746 if p == "ovh" else 129
    )
    check(not page["IsTruncated"], "partial")
    return [item["Key"] for item in page.get("Contents", [])], lambda name, n: bounded(
        client.get_object(Bucket=bucket, Key=name)["Body"], n
    )


def storage(worker, check, identifier, records, bounded, unpack, canonical):
    inventory = worker.c.get("inventory")
    check(isinstance(inventory, dict) and 0 < len(inventory) <= 128, "inventory")
    names, read = bucket_reader(worker, check, identifier, bounded)
    prefix = worker.c["prefix"]
    files = sorted(
        k for k in names if k != prefix and not k.lower().endswith("/manifest.json")
    )
    check(files, "waiting")
    check(files == sorted(inventory), "partial")
    rows = []
    check(selected_parts(worker, files) == files, "partial")
    for k in files:
        check(
            k.startswith(prefix)
            and ".." not in k.split("/")
            and k.lower().endswith(
                (".csv", ".csv.gz", ".parquet", ".jsonl", ".jsonl.gz", ".zip")
            ),
            "invalid_partition",
        )
        raw = read(k, worker.budget)
        check(hashlib.sha256(raw).hexdigest() == inventory[k], "changed_delivery")
        zipped = k.lower().endswith(".zip")
        contents = (
            csv_members(worker.p, raw, worker.budget)
            if zipped
            else [unpack(raw, worker.budget)]
        )
        before = worker.budget
        for content in contents:
            expanded = len(content)
            parquet = content.startswith(b"PAR1")
            if parquet:
                import io
                import pyarrow.parquet as pq

                meta = pq.ParquetFile(io.BytesIO(content)).metadata
                expanded = max(
                    expanded,
                    sum(
                        meta.row_group(i).total_byte_size
                        for i in range(meta.num_row_groups)
                    ),
                )
            part = records(content, 50000 - len(rows), worker.budget)
            check(part, "partial")
            worker.budget -= max(expanded, sum(len(canonical(row)) for row in part))
            check(worker.budget >= 0, "too_large")
            rows.extend(source_row(worker, row, parquet) for row in part)
        worker.budget = min(worker.budget, before - len(raw))
        check(worker.budget >= 0, "too_large")
    return rows


def query(worker, check, identifier, limit, materialize):
    c = worker.c
    start, end = worker.start, worker.end
    if worker.p == "gcp":
        from google.cloud import bigquery as bq

        project = identifier(c["project"])
        table = c["view"]
        check(
            re.fullmatch(r"[a-zA-Z0-9_-]+\.[a-zA-Z0-9_]+\.[a-zA-Z0-9_-]+", table),
            "scope",
        )
        options = {}
        if worker.secret.get("HB_FOCUS_CREDENTIALS"):
            from google.oauth2.service_account import Credentials

            options["credentials"] = Credentials.from_service_account_file(
                worker.secret["HB_FOCUS_CREDENTIALS"]
            )
        client = bq.Client(
            project=project, location=identifier(c["location"]), **options
        )
        check(0 < int(c["max_bytes"]) <= 10**10, "budget")
        cfg = bq.QueryJobConfig(
            maximum_bytes_billed=int(c["max_bytes"]),
            use_legacy_sql=False,
            query_parameters=[
                bq.ScalarQueryParameter("start", "TIMESTAMP", start),
                bq.ScalarQueryParameter("end", "TIMESTAMP", end),
                bq.ScalarQueryParameter("account", "STRING", worker.account),
            ],
        )
        sql = f"SELECT * FROM `{table}` WHERE BillingAccountId=@account AND ChargePeriodStart>=@start AND ChargePeriodStart<@end ORDER BY ChargePeriodStart LIMIT {limit + 1}"
        try:
            preview = bq.QueryJobConfig(
                dry_run=True,
                use_query_cache=False,
                use_legacy_sql=False,
                query_parameters=cfg.query_parameters,
            )
            estimate = client.query(
                sql, job_config=preview, timeout=30
            ).total_bytes_processed
            check(
                type(estimate) is int and 0 <= estimate <= int(c["max_bytes"]), "budget"
            )
            result = client.query(sql, job_config=cfg, timeout=30).result(
                timeout=90, page_size=128
            )
            fields = [field.name for field in result.schema]
            check(len(set(fields)) == len(fields))
            return materialize((dict(r.items()) for r in result))
        finally:
            client.close()
    if worker.p == "snowflake":
        import snowflake.connector

        check(re.fullmatch(r"[a-zA-Z0-9_-]+", c["org_account"]), "scope")
        conn = snowflake.connector.connect(
            account=c["org_account"],
            user=identifier(c["user"]),
            authenticator="oauth",
            token=worker.key(),
            role=identifier(c["role"]),
            warehouse=identifier(c["warehouse"]),
            login_timeout=15,
            network_timeout=60,
            session_parameters={"STATEMENT_TIMEOUT_IN_SECONDS": 60, "TIMEZONE": "UTC"},
        )
        sql = (
            'SELECT * FROM SNOWFLAKE.BILLING.FOCUS_COST_USAGE_V1_3 WHERE "BillingAccountId"=%s AND "ChargePeriodStart">=%s AND "ChargePeriodStart"<%s ORDER BY "ChargePeriodStart" LIMIT '
            + str(limit + 1)
        )
    else:
        from databricks import sql as dbsql

        check(
            re.fullmatch(r"[a-zA-Z0-9_]+\.[a-zA-Z0-9_]+\.[a-zA-Z0-9_]+", c["view"])
            and re.fullmatch(r"[a-z0-9-]+\.cloud\.databricks\.com", c["host"]),
            "scope",
        )
        from datetime import datetime, timedelta, timezone

        epoch = datetime(1970, 1, 1, tzinfo=timezone.utc)
        step = timedelta(microseconds=1)
        start, end = (start - epoch) // step, (end - epoch) // step
        periods = (
            "ChargePeriodStart",
            "ChargePeriodEnd",
            "BillingPeriodStart",
            "BillingPeriodEnd",
        )
        converted = ", ".join(f"unix_micros({name}) AS {name}" for name in periods)
        conn = dbsql.connect(
            server_hostname=c["host"],
            http_path="/sql/1.0/warehouses/" + identifier(c["warehouse"]),
            access_token=worker.key(),
            _socket_timeout=60,
            session_configuration={"TIMEZONE": "UTC"},
        )
        sql = (
            f"SELECT * EXCEPT ({', '.join(periods)}), {converted} FROM {c['view']} "
            "WHERE BillingAccountId=? AND ChargePeriodStart>=timestamp_micros(?) "
            f"AND ChargePeriodStart<timestamp_micros(?) ORDER BY ChargePeriodStart LIMIT {limit + 1}"
        )
    try:
        with conn.cursor() as cursor:
            cursor.execute(sql, (worker.account, start, end))
            keys = [column[0] for column in cursor.description]
            check(len(set(keys)) == len(keys))

            def results():
                while batch := cursor.fetchmany(128):
                    for row in batch:
                        item = dict(zip(keys, row, strict=True))
                        if worker.p == "databricks":
                            for name in periods:
                                value = item[name]
                                check(type(value) is int, "period")
                                item[name] = epoch + step * value
                        yield item

            return materialize(results())
    finally:
        conn.close()
