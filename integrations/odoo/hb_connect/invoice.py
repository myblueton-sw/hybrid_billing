import hashlib
import json
import re
from decimal import Decimal

from odoo import api, fields, models
from odoo.exceptions import AccessError, ValidationError


_permit = object()


def require(condition):
    if not condition:
        raise ValidationError("The invoice does not match the approved connection or draft.")


def digest(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True, default=str).encode()).hexdigest()


def check_lines(move, rows, scope):
    lines = move.invoice_line_ids.sorted(lambda line: (line.sequence, line.id))
    require(len(lines) == len(rows))
    for line, row in zip(lines, rows):
        require(line.product_id.id == scope["Product"] and line.tax_ids.ids == [scope["Tax"]])
        require(line.quantity == 1 and line.discount == 0)
        require(Decimal(str(line.price_subtotal)) == Decimal(row["Net"]))
        require(Decimal(str(line.price_total)) == Decimal(row["Gross"]))


def fingerprint(move):
    return digest([
        move.company_id.id, move.journal_id.id, move.partner_id.id, move.currency_id.id,
        move.invoice_date, move.date, move.invoice_date_due, move.move_type, move.ref,
        move.fiscal_position_id.id, move.invoice_payment_term_id.id, move.auto_post,
        move.amount_untaxed, move.amount_tax, move.amount_total, move.partner_bank_id.id,
        [[line.id, line.account_id.id, line.partner_id.id, line.currency_id.id,
          line.product_id.id, line.quantity, line.price_unit, line.discount, line.name if line.display_type != "payment_term" else None,
          line.tax_ids.ids, line.tax_line_id.id, line.date_maturity, line.analytic_distribution,
          line.balance, line.amount_currency] for line in move.line_ids.sorted("id")],
    ])


class Receipt(models.Model):
    _name = "hb.receipt"
    _description = "Hybrid Billing invoice receipt"

    reference = fields.Char(required=True)
    payload = fields.Char(required=True)
    original = fields.Char(required=True)
    binding = fields.Char(required=True)
    service = fields.Many2one("res.users", required=True)
    move = fields.Many2one("account.move", required=True, ondelete="restrict")
    approver = fields.Many2one("res.users")
    number = fields.Char()
    _key = models.Constraint("unique(reference)", "Submission already exists.")
    _invoice = models.Constraint("unique(move)", "Invoice is already linked.")

    def _config(self, uid, partner):
        raw = self.env["ir.config_parameter"].sudo().get_param("hb_connect.user.%s" % uid)
        require(raw)
        cfg = json.loads(raw)
        if "Customers" in cfg:
            customer = cfg.pop("Customers").get(str(partner))
            require(isinstance(customer, str) and re.fullmatch(r"C[0-9]{4}", customer))
            require(cfg["Scope"]["Connection"] == "msp" and cfg["Scope"]["Customer"] == 0)
            cfg["Scope"].update(Customer=partner, Connection="msp-" + customer)
        return cfg

    def _allowed(self, scope):
        user = self.env.user
        if self.env.su or not user.has_group("hb_connect.service") or user.has_group("account.group_account_invoice") or user.has_group("hb_connect.finance"):
            raise AccessError("A dedicated submission account is required.")
        cfg = self._config(user.id, scope["Customer"])
        require(scope == cfg["Scope"] and scope["Provider"] == "odoo19")
        require(scope["Company"] in user.company_ids.ids)
        return cfg

    def _binding(self, cfg):
        s = cfg["Scope"]
        env = self.sudo().with_context({}, allowed_company_ids=[s["Company"]]).env
        company = env["res.company"].browse(s["Company"])
        journal = env["account.journal"].browse(cfg["Journal"])
        require(company.exists() and company.active and company.currency_id.name == s["Currency"] and company.currency_id.active)
        require(journal.exists() and journal.active and journal.company_id == company and journal.type == "sale")
        require(not journal.currency_id or journal.currency_id == company.currency_id)
        require(not getattr(journal, "edi_format_ids", False))
        partner = env["res.partner"].browse(s["Customer"])
        product = env["product.product"].browse(s["Product"])
        tax = env["account.tax"].browse(s["Tax"])
        require(all(x.exists() and x.active and x.company_id == company for x in (partner, product, tax)))
        require(product.sale_ok and tax.type_tax_use == "sale" and tax.amount_type == "percent")
        included = cfg.get("PriceIncluded", False)
        per_line = cfg.get("PerLine", False)
        require(type(included) is bool and type(per_line) is bool and tax.price_include == included)
        require(not per_line or company.tax_calculation_rounding_method == "round_per_line")
        require(tax.tax_group_id.id == cfg["TaxGroup"] and Decimal(str(tax.amount)) == Decimal(cfg["Rate"]))
        return env

    @api.model
    def hb_exchange(self, scope, invoice, operation):
        cfg = self._allowed(scope)
        env = self._binding(cfg)
        if operation == "check":
            return {"State": "mapping_checked", "RatePPM": int(Decimal(cfg["Rate"]) * 10000), "PerLine": cfg.get("PerLine", False)}
        require(operation in ("submit", "status"))
        per_line = cfg.get("PerLine", False)
        keys = {"Key", "Date", "Net", "Tax", "Gross"}
        require(set(invoice) == (keys | {"Lines"} if per_line else keys))
        rows = invoice["Lines"] if per_line else [invoice]
        require(isinstance(rows, list) and 1 <= len(rows) <= 100)
        amounts = ("Net", "Tax", "Gross")
        if per_line:
            require(all(isinstance(row, dict) and set(row) == set(amounts) for row in rows))
        scale = env.company.currency_id.decimal_places
        pattern = r"(?:0|[1-9][0-9]{0,10})" + (r"\.[0-9]{%d}" % scale if scale else "")
        for row in [invoice, *rows]:
            require(all(isinstance(row[k], str) and re.fullmatch(pattern, row[k]) for k in amounts))
            require(Decimal(row["Net"]) > 0 and Decimal(row["Gross"]) == Decimal(row["Net"]) + Decimal(row["Tax"]))
        require(all(sum(Decimal(row[k]) for row in rows) == Decimal(invoice[k]) for k in amounts))
        require(re.fullmatch(r"[A-Za-z0-9_.-]{1,96}", invoice["Key"]))
        ref = digest([scope["Workspace"], scope["Entity"], scope["Connection"], invoice["Key"]])
        receipt = env["hb.receipt"].search([("reference", "=", ref)])
        if not receipt:
            require(operation == "submit")
            date = fields.Date.to_date(invoice["Date"])
            require(date and date.isoformat() == invoice["Date"])
            price = "Gross" if cfg.get("PriceIncluded", False) else "Net"
            with self.env.cr.savepoint():
                move = env["account.move"].create({
                    "move_type": "out_invoice", "journal_id": cfg["Journal"], "company_id": scope["Company"],
                    "partner_id": scope["Customer"], "invoice_date": date, "date": date, "ref": invoice["Key"],
                    "currency_id": env.company.currency_id.id, "auto_post": "no",
                    "invoice_line_ids": [fields.Command.create({
                        "product_id": scope["Product"], "quantity": 1, "price_unit": row[price],
                        "discount": 0, "tax_ids": [fields.Command.set([scope["Tax"]])],
                    }) for row in rows],
                })
                env.flush_all()
                require(move.state == "draft" and move.date == date and move.invoice_date == date)
                require(move.company_id.id == scope["Company"] and move.partner_id.id == scope["Customer"])
                require(move.invoice_line_ids.product_id.ids == [scope["Product"]] and move.invoice_line_ids.tax_ids.ids == [scope["Tax"]])
                check_lines(move, rows, scope)
                actual = (move.amount_untaxed, move.amount_tax, move.amount_total)
                require(all(Decimal(str(v)) == Decimal(invoice[k]) for k, v in zip(("Net", "Tax", "Gross"), actual)))
                receipt = env["hb.receipt"].create({
                    "reference": ref, "payload": digest(invoice), "original": fingerprint(move),
                    "binding": digest(cfg), "service": self.env.uid, "move": move.id,
                })
        require(receipt.service.id == self.env.uid and receipt.binding == digest(cfg) and receipt.payload == digest(invoice))
        move = receipt.move
        require((move.state == "draft" and not receipt.approver and fingerprint(move) == receipt.original)
                or (move.state == "posted" and receipt.approver and receipt.number == move.name))
        check_lines(move, rows, scope)
        totals = (move.amount_untaxed, move.amount_tax, move.amount_total)
        require(move.company_id.id == scope["Company"] and move.currency_id.name == scope["Currency"])
        require(move.partner_id.id == scope["Customer"] and move.ref == invoice["Key"])
        require(all(Decimal(str(v)) == Decimal(invoice[k]) for k, v in zip(("Net", "Tax", "Gross"), totals)))
        return {"Key": invoice["Key"], "ID": move.id, "State": move.state, "Number": receipt.number or "",
                "Currency": move.currency_id.name,
                **{k: format(Decimal(str(v)), f".{move.currency_id.decimal_places}f")
                   for k, v in zip(("Net", "Tax", "Gross"), totals)}}


class Invoice(models.Model):
    _inherit = "account.move"

    hb_linked = fields.Boolean(compute="_hb_linked")

    def _hb_receipts(self):
        return self.env["hb.receipt"].sudo().search([("move", "in", self.ids)])

    def _hb_linked(self):
        ids = set(self._hb_receipts().move.ids)
        for move in self:
            move.hb_linked = move.id in ids

    def action_hb_approve(self):
        self.ensure_one()
        self.check_access("write")
        user = self.env.user
        if self.env.su or not user.has_group("hb_connect.finance") or user.has_group("hb_connect.service") or not user.has_group("account.group_account_invoice"):
            raise AccessError("Independent finance approval is required.")
        move = self.with_context({}, allowed_company_ids=[self.company_id.id])
        move.env.flush_all()
        cr = move.env.cr
        cr.execute("SELECT id FROM account_move WHERE id=%s FOR UPDATE", [move.id])
        cr.execute("SELECT id FROM account_move_line WHERE move_id=%s ORDER BY id FOR UPDATE", [move.id])
        cr.execute("SELECT id FROM hb_receipt WHERE move=%s FOR UPDATE", [move.id])
        move.env.invalidate_all()
        receipt = move._hb_receipts()
        require(receipt and not receipt.approver and move.state == "draft")
        require(user.id not in (receipt.service.id, move.create_uid.id))
        cfg = receipt._config(receipt.service.id, move.partner_id.id)
        require(receipt.binding == digest(cfg) and receipt.service.active)
        receipt._binding(cfg)
        require(fingerprint(move) == receipt.original and move.auto_post == "no")
        move.with_context(hb_permit=_permit)._post(soft=False)
        require(move.state == "posted" and move.name and move.name != "/" and fingerprint(move) == receipt.original)
        receipt.write({"approver": user.id, "number": move.name})
        return True

    def _post(self, soft=True):
        if self._hb_receipts():
            require(len(self) == 1 and not self.env.su and self.env.context.get("hb_permit") is _permit)
        return super()._post(soft=soft)

    def write(self, vals):
        if "state" in vals and self.env.context.get("hb_permit") is not _permit:
            require(not self._hb_receipts())
        return super().write(vals)

    def button_draft(self):
        require(not self._hb_receipts())
        return super().button_draft()
