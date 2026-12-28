import hashlib
import re


def bucket_reader(worker, check, identifier, bounded):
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
        check(
            config["tenancy"] == worker.account and region == config["region"], "scope"
        )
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
    page = client.list_objects_v2(Bucket=bucket, Prefix=prefix, MaxKeys=129)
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
    for k in files:
        check(
            k.startswith(prefix)
            and ".." not in k.split("/")
            and k.lower().endswith(
                (".csv", ".csv.gz", ".parquet", ".jsonl", ".jsonl.gz")
            ),
            "invalid_partition",
        )
        raw = read(k, worker.budget)
        check(hashlib.sha256(raw).hexdigest() == inventory[k], "changed_delivery")
        content = unpack(raw, worker.budget)
        expanded = len(content)
        if content.startswith(b"PAR1"):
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
        worker.budget -= max(
            len(raw), expanded, sum(len(canonical(row)) for row in part)
        )
        check(worker.budget >= 0, "too_large")
        rows.extend(part)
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
        result = client.query(sql, job_config=cfg, timeout=30).result(
            timeout=90, page_size=128
        )
        return materialize((dict(r.items()) for r in result))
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
            session_parameters={"STATEMENT_TIMEOUT_IN_SECONDS": 60},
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
        conn = dbsql.connect(
            server_hostname=c["host"],
            http_path="/sql/1.0/warehouses/" + identifier(c["warehouse"]),
            access_token=worker.key(),
            _socket_timeout=60,
        )
        sql = f"SELECT * FROM {c['view']} WHERE BillingAccountId=? AND ChargePeriodStart>=? AND ChargePeriodStart<? ORDER BY ChargePeriodStart LIMIT {limit + 1}"
    try:
        with conn.cursor() as cursor:
            cursor.execute(sql, (worker.account, start, end))
            keys = [column[0] for column in cursor.description]
            check(len(set(keys)) == len(keys))

            def results():
                while batch := cursor.fetchmany(128):
                    for row in batch:
                        yield dict(zip(keys, row, strict=True))

            return materialize(results())
    finally:
        conn.close()
