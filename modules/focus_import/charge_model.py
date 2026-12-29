import gzip
import hashlib
import re
from collections import Counter
from decimal import Decimal, InvalidOperation
from pathlib import Path
from types import SimpleNamespace

from .cost_inputs import CostInputs
from .first_read import canonical, decode, require, timestamp
from .delivery_stream import ROWS, TOTAL

PROFILE_BYTES = Path(__file__).with_name("charge_profiles.json").read_bytes()
REGISTRY = decode(PROFILE_BYTES)
FIELDS = REGISTRY["fields"]
PROFILES = REGISTRY["profiles"]
MAPPING = "charges-1-" + hashlib.sha256(PROFILE_BYTES).hexdigest()
EVIDENCE = {
    name: {
        key: state for state, names in spec["evidence"].items() for key in names.split()
    }
    for name, spec in PROFILES.items()
}
ALIASES = {
    "cloudflare": {
        "ServiceName": "x_ProductFamilyName",
        "ServiceCategory": "x_ProductCategoryName",
        "SkuMeter": "x_BillableMetricName",
    },
    "huawei": {"CommitmentDiscountId": "CommitmentDiscountID"},
    "oci": {"ConsumedQuantity": "UsageQuantity", "ConsumedUnit": "UsageUnit"},
    "atlas": {"InvoiceIssuerName": "InvoiceIssuer"},
}
MONEY = dict.fromkeys(
    ("BilledCost", "EffectiveCost", "ListCost", "ContractedCost"), "BillingCurrency"
)
MONEY["PricingCurrencyEffectiveCost"] = "PricingCurrency"
QUANTITY = {
    "ConsumedQuantity": "ConsumedUnit",
    "PricingQuantity": "PricingUnit",
    "CommitmentDiscountQuantity": "CommitmentDiscountUnit",
}
MEASURES = MONEY | QUANTITY
PRIVATE = set(
    "CredentialId PrincipalId RequesterDetails ChargeDescription BillingAccountName BillingAccountId SubAccountName ResourceName AllocatedResourceName CommitmentDiscountName".split()
)
NESTED = set(
    "Tags AllocatedTags AllocatedMethodDetails ContractApplied SkuPriceDetails CommitmentProgramEligibilityDetails".split()
)
PRICES = {key for key in FIELDS if key.endswith("UnitPrice")}
DIMENSIONS = FIELDS.keys() - PRICES - PRIVATE - NESTED - MEASURES.keys()
TYPED = DIMENSIONS | MEASURES.keys() | PRICES
TAG_KEYS = {"team", "environment", "service", "project", "costCenter"}
NUMBER = re.compile(r"[+-]?(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:[Ee][+-]?[0-9]+)?")


def numeric(value):
    raw = str(value)
    if len(raw) > 100 or not NUMBER.fullmatch(raw):
        return None
    try:
        n = Decimal(raw)
    except InvalidOperation:
        return None
    if (
        abs(n.adjusted()) > 36
        or len(n.as_tuple().digits) > 38
        or n.as_tuple().exponent < -30
    ):
        return None
    return n


def scalar(value):
    return isinstance(value, str) and 0 < len(value) <= 512 and value.isprintable()


def tags(value):
    if isinstance(value, str):
        if len(value) > 65536:
            return None
        try:
            value = decode(value)
        except (ValueError, RecursionError):
            return None
    if isinstance(value, dict):
        value = [{"key": k, "value": v} for k, v in value.items()]
    if not isinstance(value, list) or len(value) > 256:
        return None
    out = set()
    for item in value:
        if not isinstance(item, dict):
            return None
        key = item.get("key", item.get("Key"))
        val = item.get("value", item.get("Value"))
        ns = item.get("x_Namespace", "") or ""
        if not scalar(key) or not isinstance(val, str) or (ns and not scalar(ns)):
            return None
        if key in TAG_KEYS and scalar(val):
            out.add((ns, key, val))
    return sorted(out)


class Charge:
    def __init__(self, provider, row, ordinal):
        self.provider = provider
        self.ordinal = ordinal
        self.start = timestamp(row["ChargePeriodStart"])
        self.values = {}
        self.issues = {}
        self.mapped = {}
        self.labels = None
        aliases = ALIASES.get(provider, {})
        for key in (row.keys() & TYPED) | aliases.keys():
            raw = row.get(key)
            alias = aliases.get(key)
            if raw in (None, "") and alias and row.get(alias) not in (None, ""):
                raw = row[alias]
                self.mapped[key] = alias
            if raw in (None, ""):
                if key in row:
                    self.issues[key] = "source_null"
                continue
            if key in MEASURES or key in PRICES:
                val = numeric(raw)
            elif key in ("PricingCurrency", "BillingCurrency"):
                val = (
                    raw
                    if isinstance(raw, str) and re.fullmatch("[A-Z]{3}", raw)
                    else None
                )
            else:
                val = raw if scalar(raw) else None
            if val is None:
                self.issues[key] = "invalid"
            else:
                self.values[key] = val
        source = (
            "x_Tags"
            if provider == "gcp" and row.get("x_Tags") not in ("", None, "[]", [])
            else "Tags"
        )
        if source in row:
            self.labels = tags(row[source])
            if self.labels is None:
                self.issues["Tags"] = (
                    "source_null" if row[source] in (None, "") else "invalid"
                )
            elif source != "Tags":
                self.mapped["Tags"] = source
        if provider == "coreweave":
            for key in MONEY:
                self.values.pop(key, None)
                self.issues[key] = "unsupported_by_provider"
        if provider == "databricks":
            for key in MONEY:
                if self.values.get(key) == 0 and self.values.get("ConsumedQuantity"):
                    self.values.pop(key, None)
                    self.issues[key] = "unverified_rate"
        for key, unit in MEASURES.items():
            if key in self.values and unit not in self.values:
                self.values.pop(key)
                self.issues[key] = "invalid_unit"
        if provider != "coreweave":
            require(
                "BilledCost" in self.values
                or self.issues.get("BilledCost") == "unverified_rate"
            )
        else:
            require("ConsumedQuantity" in self.values)

    def state(self, key):
        if key in self.values or (key == "Tags" and self.labels is not None):
            return "present"
        if key in self.issues:
            return self.issues[key]
        if EVIDENCE[self.provider].get(key) == "Z":
            return "unsupported_by_provider"
        if PROFILES[self.provider]["version"] not in FIELDS[key].split():
            return "absent_by_version"
        return "missing"


class Controls:
    def __init__(self, provider):
        require(provider in PROFILES, "schema")
        self.provider = provider
        self.count = 0
        self.seen = Counter()
        self.hash = hashlib.sha256()
        self.headers = set()

    def add(self, row):
        self.count += 1
        charge = Charge(self.provider, row, self.count)
        self.headers.update(row)
        require(len(self.headers) <= 1024, "too_large")
        for name in MEASURES:
            self.seen[name + "." + charge.state(name)] += 1
        self.hash.update(
            canonical(
                [self.count, charge.values, charge.issues, charge.mapped, charge.labels]
            )
            + b"\n"
        )
        return charge

    def seal(self):
        return dict(
            mapping=MAPPING,
            version=PROFILES[self.provider]["version"],
            rows=self.count,
            coverage=dict(self.seen),
            normalized=self.hash.hexdigest(),
            schema=hashlib.sha256(canonical(sorted(self.headers))).hexdigest(),
        )


def verified_charges(path, receipt, config, body):
    require(0 < receipt["rows"] <= ROWS and 0 < receipt["bytes"] <= TOTAL, "too_large")
    count = Controls(config["provider"])
    legacy = CostInputs(SimpleNamespace(p=config["provider"]))
    h = hashlib.sha256()
    size = 0
    with gzip.open(path, "rb") as stream:
        for _ in range(receipt["rows"]):
            data = stream.readline((4 << 20) + 1)
            size += len(data)
            require(
                data.endswith(b"\n") and size <= receipt["bytes"], "invalid_delivery"
            )
            h.update(data)
            row = decode(data)
            require(row["BillingAccountId"] == config["account"], "scope")
            legacy.add(row)
            yield count.add(row), row
        require(
            not stream.read(1)
            and size == receipt["bytes"]
            and h.hexdigest() == receipt["digest"],
            "invalid_delivery",
        )
    require(canonical(legacy.data()) == body, "partial")
    if "detail" in receipt:
        require(receipt["detail"] == count.seal(), "conflict")
