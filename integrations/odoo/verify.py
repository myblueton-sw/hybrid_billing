import json

from odoo import fields
from odoo.exceptions import AccessError, ValidationError


def check(env):
    def actor(name, groups):
        return env["res.users"].with_context(no_reset_password=True).create({
            "name": name, "login": name,
            "group_ids": [fields.Command.set([env.ref("base.group_user").id] + [env.ref(g).id for g in groups])],
        })

    def denied(fn):
        try:
            with env.cr.savepoint():
                fn()
        except (AccessError, ValidationError):
            return
        raise AssertionError("Unexpected approval")

    company = env.company
    assert company.currency_id.name == "USD"
    journal = env["account.journal"].search([("type", "=", "sale"), ("company_id", "=", company.id)], limit=1)
    service = actor("hb-fixture-service", ["hb_connect.service"])
    reviewer = actor("hb-fixture-reviewer", ["hb_connect.finance", "account.group_account_invoice"])
    partner = env["res.partner"].create({"name": "Test customer", "company_id": company.id})
    product = env["product.product"].create({"name": "Test service", "type": "service", "company_id": company.id})
    group = env["account.tax.group"].create({"name": "Tax 10%", "company_id": company.id})
    tax = env["account.tax"].create({"name": "Test sale %s" % service.id, "amount_type": "percent", "type_tax_use": "sale", "amount": 10, "tax_group_id": group.id, "company_id": company.id})
    scope = {"Workspace": "test", "Connection": "one", "Entity": "sample", "Provider": "odoo19", "Company": company.id,
             "Currency": "USD", "Customer": partner.id, "Product": product.id, "Tax": tax.id}
    cfg = {"Scope": scope, "Journal": journal.id, "Rate": "10", "TaxGroup": group.id}
    env["ir.config_parameter"].sudo().set_param("hb_connect.user.%s" % service.id, json.dumps(cfg))
    api = env["hb.receipt"].with_user(service)
    data = {"Key": "try-one-%s" % service.id, "Date": fields.Date.today().isoformat(), "Net": "10.00", "Tax": "1.00", "Gross": "11.00"}
    assert api.hb_exchange(scope, {}, "check")["State"] == "mapping_checked"
    denied(lambda: api.hb_exchange(dict(scope, Workspace="elsewhere"), data, "submit"))
    denied(lambda: api.hb_exchange(scope, dict(data, Gross="12.00"), "submit"))
    denied(lambda: api.hb_exchange(scope, data, "post"))
    first = api.hb_exchange(scope, data, "submit")
    assert first["State"] == "draft" and first == api.hb_exchange(scope, data, "submit")
    denied(lambda: api.hb_exchange(scope, dict(data, Net="30.00"), "submit"))
    move = env["account.move"].browse(first["ID"]).with_user(reviewer)
    denied(lambda: move.with_user(service).action_hb_approve())
    denied(lambda: move.sudo().action_hb_approve())
    denied(lambda: move.action_post())
    assert move.action_hb_approve()
    result = api.hb_exchange(scope, data, "status")
    assert result["State"] == "posted" and result["Number"]
    denied(lambda: move.action_hb_approve())
    denied(lambda: move.button_draft())
    second = api.hb_exchange(scope, dict(data, Key="try-two-%s" % service.id), "submit")
    changed = env["account.move"].browse(second["ID"]).with_user(reviewer)
    changed.write({"ref": "changed"})
    denied(lambda: changed.action_hb_approve())
    print("PASS mapping, draft, approval, posting, readback, duplicate and denial checks")


check(env)
env.cr.rollback()
