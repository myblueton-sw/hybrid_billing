import datetime
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile
import threading
import time
from decimal import Decimal

from odoo import api, fields, http
from odoo.exceptions import AccessError, ValidationError
from odoo.service.server import RequestHandler
from werkzeug.serving import make_server


CASES = {
    "us": ("USD", 2, "sale_tax_template", "8.25", "13.86", "1.14", "15.00"),
    "kr": ("KRW", 0, "l10n_kr_Sales_10_ti", "10", "14", "1", "15"),
    "ae": ("AED", 2, "uae_sale_tax_5_dubai", "5", "14.28", "0.72", "15.00"),
    "sa": ("SAR", 2, "sa_sales_tax_15", "15", "13.04", "1.96", "15.00"),
}


def verify(env):
    mode = os.environ.get("HB_ODOO_DRAFT_ONLY", "")
    assert mode in ("", "1")
    draft_only = mode == "1"
    if draft_only:
        assert os.environ.get("HB_SETTINGS_BROWSER") and os.environ.get("HB_COUNTRY_QA_OUTPUT")
    country = env.company.country_id.code.lower()
    assert env.company.chart_template == ("generic_coa" if country == "us" else country)
    currency, scale, code, rate, net, tax_amount, gross = CASES[country]
    db = "hyb566" + country
    assert __debug__ and env.cr.dbname == db and env.company.country_id.code.lower() == country
    assert env.company.currency_id.name == currency and env.company.currency_id.decimal_places == scale
    assert env.company.name == "HB Regional Test " + country.upper()
    assert not env["ir.mail_server"].search_count([]) and not env["account.move"].search_count([])
    root = Path(os.environ["HB_QA_ROOT"]).resolve()
    output = Path(os.environ["HB_QA_OUTPUT"]).resolve()
    company = env.company
    journal = env["account.journal"].search([("type", "=", "sale"), ("company_id", "=", company.id)], limit=1)
    tax = env.ref(f"account.{company.id}_{code}")
    address = {}
    if country == "us":
        assert company.tax_calculation_rounding_method == "round_per_line"
        state = env["res.country.state"].search([("country_id", "=", company.country_id.id), ("code", "=", "CA")])
        state.ensure_one()
        address = dict(state_id=state.id, city="San Francisco", zip="94105")
        company.write(dict(address, name="HB Test Seller Inc. (Delaware)", company_registry="US-DE-TEST-569"))
        group = env["account.tax.group"].create({"name": "Synthetic SF sale", "company_id": company.id})
        tax = tax.copy({"name": "Synthetic SF sale 8.25%", "amount": float(rate), "tax_group_id": group.id})
    assert journal and tax and tax.price_include == (country == "kr")

    def actor(role, groups):
        return env["res.users"].with_context(no_reset_password=True).create({
            "name": role, "login": role + "-" + secrets.token_hex(5),
            "company_id": company.id, "company_ids": [fields.Command.set([company.id])],
            "group_ids": [fields.Command.set([env.ref("base.group_user").id] + [env.ref(g).id for g in groups])],
        })

    def denied(fn):
        try:
            with env.cr.savepoint():
                fn()
        except (AccessError, ValidationError):
            return
        raise AssertionError("Expected refusal")

    service = actor("Regional submission", ["hb_connect.service"])
    reviewer = actor("Finance reviewer", ["hb_connect.finance", "account.group_account_invoice"])
    partner = env["res.partner"].create({**address, "name": "Regional test customer", "country_id": company.country_id.id, "company_id": company.id})
    product = env["product.product"].create({"name": "Cloud usage", "type": "service", "company_id": company.id})
    scope = dict(Workspace="sample-workspace", Entity="sample-le-seller", Connection="regional-"+country,
                 Provider="odoo19", Currency=currency, Company=company.id, Customer=partner.id, Product=product.id, Tax=tax.id)
    cfg = dict(Scope=scope, Journal=journal.id, Rate=rate, TaxGroup=tax.tax_group_id.id, PriceIncluded=tax.price_include, PerLine=country!="sa")
    param = "hb_connect.user.%s" % service.id
    params = env["ir.config_parameter"].sudo()
    client = env["hb.receipt"].with_user(service)
    for bad in (dict(cfg, PriceIncluded="false"), dict(cfg, PriceIncluded=not tax.price_include),
                dict(cfg, PerLine="true"), dict(cfg, Journal=journal.id+10000)):
        params.set_param(param, json.dumps(bad))
        denied(lambda: client.hb_exchange(scope, {}, "check"))
    if country == "sa":
        assert company.tax_calculation_rounding_method == "round_globally"
        params.set_param(param, json.dumps(dict(cfg, PerLine=True)))
        denied(lambda: client.hb_exchange(scope, {}, "check"))
    if country == "us":
        params.set_param(param, json.dumps(dict(cfg, Rate="10")))
        denied(lambda: client.hb_exchange(scope, {}, "check"))
        params.set_param(param, json.dumps(cfg))
        with env.cr.savepoint():
            company.tax_calculation_rounding_method = "round_globally"
            denied(lambda: client.hb_exchange(scope, {}, "check"))
            company.tax_calculation_rounding_method = "round_per_line"
        assert client.hb_exchange(scope, {}, "check") == {"State": "mapping_checked", "PerLine": True, "RatePPM": 82500}
        with env.cr.savepoint() as sample:
            line = dict(Net="0.07", Tax="0.01", Gross="0.08")
            rounding = dict(Key="us-cent-check", Date=fields.Date.today().isoformat(), Net="0.14",
                            Tax="0.02", Gross="0.16", Lines=[line, line])
            result = client.hb_exchange(scope, rounding, "submit")
            assert result["State"] == "draft" and result["Tax"] == "0.02"
            sample.close(rollback=True)
        assert not env["account.move"].search_count([]) and not env["hb.receipt"].search_count([])
    params.set_param(param, json.dumps(cfg))
    assert client.hb_exchange(scope, {}, "check")["State"] == "mapping_checked"
    for key in ("Company", "Customer"):
        denied(lambda: client.hb_exchange(dict(scope, **{key: scope[key]+1}), {}, "check"))
    denied(lambda: client.search([]))
    password = secrets.token_urlsafe(32)
    reviewer.write({"password": password})
    expiry = datetime.datetime.now(datetime.UTC).replace(tzinfo=None) + datetime.timedelta(minutes=10)
    token = env["res.users.apikeys"].with_user(service).sudo()._generate("rpc", "regional-check", expiry)
    env.cr.commit()
    listener = make_server("127.0.0.1", 0, http.root, threaded=True, request_handler=RequestHandler)
    threading.Thread(target=listener.serve_forever, daemon=True).start()

    def observe(move_id, posted=None):
        with env.registry.cursor() as cursor:
            fresh = api.Environment(cursor, env.uid, {})
            receipt = fresh["hb.receipt"].search([])
            receipt.ensure_one()
            assert fresh["account.move"].search_count([]) == 1
            move = receipt.move
            assert move.id == move_id and receipt.service == service and move.ref.startswith("monthly-")
            assert move.company_id.id == company.id and move.partner_id.id == partner.id and move.journal_id.id == journal.id
            assert move.currency_id.name == currency and move.currency_id.decimal_places == scale
            assert move.invoice_date.isoformat() == (work/"date").read_text() and move.auto_post == "no"
            assert len(move.invoice_line_ids) == (1 if country == "sa" else 2)
            for actual, expected in zip((move.amount_untaxed, move.amount_tax, move.amount_total), (net, tax_amount, gross)):
                assert Decimal(str(actual)) == Decimal(expected)
            if country == "us":
                assert move.invoice_date.isoformat() == "2026-11-17"
                assert move.company_id.company_registry == "US-DE-TEST-569" and move.company_id.name.endswith("(Delaware)")
                for party in (move.company_id, move.partner_id, move.partner_shipping_id):
                    assert (party.country_id.code, party.state_id.code, party.city, party.zip) == ("US", "CA", "San Francisco", "94105")
                amounts = sorted((Decimal(str(line.price_subtotal)), Decimal(str(line.price_total))) for line in move.invoice_line_ids)
                assert amounts == [(Decimal("4.39"), Decimal("4.75")), (Decimal("9.47"), Decimal("10.25"))]
                assert move.invoice_line_ids.tax_ids == fresh["account.tax"].browse(tax.id)
            if posted:
                assert move.state == "posted" and receipt.approver.id == reviewer.id and posted["Key"] == move.ref
                assert posted["ID"] == move_id and posted["Number"] == receipt.number == move.name
            else:
                assert move.state == "draft" and not receipt.approver
            return move.ref

    with tempfile.TemporaryDirectory() as temp:
        work = Path(temp)
        config = dict(os.environ, HB_AUTO_OUT=temp, HB_AUTO_SCOPE=json.dumps(scope), HB_AUTO_LOCAL_PORT=str(listener.server_port),
                      HB_ODOO_TOKEN=token, HB_ODOO_DATABASE=db)
        process = subprocess.Popen([os.environ["HB_QA_BINARY"], "-test.run", "^TestAutomaticOdoo$", "-test.v"],
                                   cwd=root/"apps/api/server", env=config)
        try:
            for _ in range(1800 if draft_only else 1200):
                if (work/"draft").exists() or process.poll() is not None:
                    break
                time.sleep(.1)
            move_id = int((work/"draft").read_text())
            key = observe(move_id)
            move = env["account.move"].browse(move_id)
            if draft_only:
                assert key == (work/"issuer").read_text()
            else:
                denied(lambda: move.with_user(service).action_hb_approve())
                denied(lambda: move.with_user(reviewer).action_post())
            base = "http://127.0.0.1:%d" % listener.server_port
            payload = [base, db, reviewer.login, password, move_id, key, currency, str(output), draft_only]
            subprocess.run(["node", str(root/"tools/odoo-regional-qa.mjs")], input=json.dumps(payload), text=True, timeout=100, check=True)
            if draft_only:
                assert process.wait(timeout=100) == 0
                assert observe(move_id) == key
                print("PASS", currency, net, tax_amount, gross, "one unposted draft after recovery", move_id)
                return
            (work/"done").touch()
            assert process.wait(timeout=25) == 0
            observe(move_id, json.loads((work/"posted").read_text()))
            env.cr.rollback()
            env.invalidate_all()
            denied(lambda: move.with_user(reviewer).action_hb_approve())
            print("PASS", currency, net, tax_amount, gross, "independent approval and API readback")
        finally:
            if process.poll() is None:
                process.terminate()
                process.wait()
            listener.shutdown()
            listener.server_close()


if not __debug__:
    raise RuntimeError("Assertions required")
verify(env)
