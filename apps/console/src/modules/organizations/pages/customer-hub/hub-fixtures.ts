export const listBody = (): Record<string, unknown> => ({
 "schema": 1,
 "read_only": true,
 "profile": "msp",
 "period": "2027-01",
 "period_source": "oldest_open_run",
 "run": {
  "cycle": "bill-run-2027-01",
  "status": "in_review"
 },
 "types": [
  "external_customer"
 ],
 "type_source": "profile_default",
 "amount_basis": "rated_candidate_total",
 "matched": 6,
 "customers": [
  {
   "id": "demo-customer",
   "name": "Demo Customer",
   "type": "external_customer",
   "legal_entity": "demo-customer",
   "accounts": {
    "charged": 0,
    "total": 0,
    "unknown": 0,
    "truncated": false
   },
   "charge_absent": "not_in_run",
   "status": "not_in_run",
   "open_inquiries": {
    "state": "unavailable",
    "reason": "cases_not_wired"
   },
   "next_action": {
    "code": "start_contract",
    "target": {
     "kind": "customer",
     "id": "demo-customer"
    }
   }
  },
  {
   "id": "demo-fintech",
   "name": "Demo Fintech Ltd. (synthetic)",
   "type": "external_customer",
   "legal_entity": "demo-fintech",
   "accounts": {
    "charged": 1,
    "total": 1,
    "unknown": 0,
    "truncated": false
   },
   "charge": [
    {
     "currency": "USD",
     "amount": "32508.83"
    }
   ],
   "waived": [],
   "change_absent": "no_previous_run",
   "status": "in_review",
   "open_inquiries": {
    "state": "unavailable",
    "reason": "cases_not_wired"
   },
   "next_action": {
    "code": "decide_approval",
    "target": {
     "kind": "approval",
     "id": "demo-2027-01-fintech-azure-charge",
     "period": "2027-01"
    }
   }
  },
  {
   "id": "demo-media",
   "name": "Demo Media Group (synthetic)",
   "type": "external_customer",
   "legal_entity": "demo-media",
   "accounts": {
    "charged": 1,
    "total": 1,
    "unknown": 0,
    "truncated": false
   },
   "charge": [
    {
     "currency": "USD",
     "amount": "12396.02"
    }
   ],
   "waived": [],
   "change_absent": "no_previous_run",
   "status": "in_review",
   "open_inquiries": {
    "state": "unavailable",
    "reason": "cases_not_wired"
   },
   "next_action": {
    "code": "decide_approval",
    "target": {
     "kind": "approval",
     "id": "demo-2027-01-media-vsphere-charge",
     "period": "2027-01"
    }
   }
  },
  {
   "id": "demo-retail",
   "name": "Demo Retail Co. (synthetic)",
   "type": "external_customer",
   "legal_entity": "demo-retail",
   "accounts": {
    "charged": 1,
    "total": 1,
    "unknown": 0,
    "truncated": false
   },
   "charge": [
    {
     "currency": "USD",
     "amount": "8904.2"
    }
   ],
   "waived": [],
   "change_absent": "no_previous_run",
   "status": "in_review",
   "open_inquiries": {
    "state": "unavailable",
    "reason": "cases_not_wired"
   },
   "next_action": {
    "code": "decide_approval",
    "target": {
     "kind": "approval",
     "id": "demo-2027-01-retail-gcp-charge",
     "period": "2027-01"
    }
   }
  },
  {
   "id": "sample-le-north",
   "name": "North Holdings (sample)",
   "type": "external_customer",
   "legal_entity": "sample-le-north",
   "accounts": {
    "charged": 1,
    "total": 4,
    "unknown": 0,
    "truncated": false
   },
   "charge": [
    {
     "currency": "USD",
     "amount": "6970.11"
    }
   ],
   "waived": [],
   "change_absent": "no_previous_run",
   "status": "in_review",
   "open_inquiries": {
    "state": "unavailable",
    "reason": "cases_not_wired"
   },
   "next_action": {
    "code": "decide_approval",
    "target": {
     "kind": "approval",
     "id": "focus-2027-01-charge",
     "period": "2027-01"
    }
   }
  },
  {
   "id": "sample-le-south",
   "name": "South Trading (sample)",
   "type": "external_customer",
   "legal_entity": "sample-le-south",
   "accounts": {
    "charged": 0,
    "total": 3,
    "unknown": 0,
    "truncated": false
   },
   "charge_absent": "not_in_run",
   "status": "not_in_run",
   "open_inquiries": {
    "state": "unavailable",
    "reason": "cases_not_wired"
   },
   "next_action": {
    "code": "add_to_bill_run",
    "target": {
     "kind": "bill_run",
     "id": "2027-01",
     "period": "2027-01"
    }
   }
  }
 ],
 "account_scan": {
  "scanned": 9,
  "stopped": false,
  "budget": 2000
 },
 "omitted_sections": []
});

export const detailBody = (): Record<string, unknown> => ({
 "schema": 1,
 "read_only": true,
 "profile": "msp",
 "period": "2027-01",
 "period_source": "oldest_open_run",
 "amount_basis": "rated_candidate_total",
 "cost_rule": "candidate_input_cost",
 "customer": {
  "id": "sample-le-north",
  "name": "North Holdings (sample)",
  "type": "external_customer",
  "party_kind": "legal_entity",
  "parent": null,
  "legal_entity": {
   "id": "sample-le-north",
   "name": "North Holdings (sample)"
  },
  "billing_profiles": [
   {
    "id": "sample-profile-north",
    "name": "North invoice, USD (sample)",
    "issuer": {
     "id": "sample-le-seller",
     "name": "Sample Seller Ltd (sample)"
    },
    "buyer": {
     "id": "sample-le-north",
     "name": "North Holdings (sample)"
    },
    "payer": {
     "id": "sample-le-north",
     "name": "North Holdings (sample)"
    },
    "path": "external_invoice",
    "currency": "USD",
    "state": "active"
   }
  ],
  "currencies": [
   "USD"
  ]
 },
 "summary": {
  "run": {
   "cycle": "bill-run-2027-01",
   "status": "in_review"
  },
  "status": "in_review",
  "contracts": [
   {
    "contract": "sample-contract-01",
    "contract_name": "North managed cloud (sample)",
    "status": "in_review",
    "blockers": []
   }
  ],
  "charge": [
   {
    "currency": "USD",
    "amount": "6970.11"
   }
  ],
  "margin": [
   {
    "currency": "USD",
    "cost_basis": "billed",
    "charge": "6970.11",
    "cost": "6970.106949",
    "margin": "0.003051",
    "margin_percent": "0"
   }
  ],
  "waived": [],
  "change_absent": "no_previous_run",
  "next_action": {
   "code": "decide_approval",
   "target": {
    "kind": "approval",
    "id": "focus-2027-01-charge",
    "period": "2027-01"
   }
  }
 },
 "contracts": [
  {
   "id": "sample-contract-01",
   "name": "North managed cloud (sample)",
   "billing_profile": "sample-profile-north",
   "state": "active",
   "start": "2026-01-01",
   "currency": "USD",
   "cycle": "monthly",
   "terms": {
    "revision": 2,
    "seller": "sample-le-seller",
    "path": "resale",
    "components": [
     {
      "id": "cloud-usage",
      "kind": "provider_charge",
      "provider_payment_responsible": "sample-le-seller",
      "seller_billable": true
     },
     {
      "id": "managed-service",
      "kind": "seller_service",
      "provider_payment_responsible": "",
      "seller_billable": false
     },
     {
      "id": "support-plus",
      "kind": "seller_service",
      "provider_payment_responsible": "",
      "seller_billable": false
     }
    ]
   },
   "payment_terms": {
    "state": "unavailable",
    "reason": "issuance_payment_terms_not_wired"
   }
  },
  {
   "id": "sample-contract-02",
   "name": "North analytics (sample)",
   "billing_profile": "sample-profile-north",
   "state": "suspended",
   "start": "2026-01-01",
   "currency": "USD",
   "cycle": "monthly",
   "terms": {
    "revision": 1,
    "seller": "sample-le-seller",
    "path": "resale",
    "components": [
     {
      "id": "cloud-usage",
      "kind": "provider_charge",
      "provider_payment_responsible": "sample-le-seller",
      "seller_billable": true
     },
     {
      "id": "managed-service",
      "kind": "seller_service",
      "provider_payment_responsible": "",
      "seller_billable": false
     }
    ]
   },
   "payment_terms": {
    "state": "unavailable",
    "reason": "issuance_payment_terms_not_wired"
   }
  },
  {
   "id": "sample-contract-05",
   "name": "North data chargeback (sample)",
   "billing_profile": "sample-profile-north-cb",
   "state": "not_started",
   "start": "2027-01-01",
   "currency": "USD",
   "cycle": "monthly",
   "terms": {
    "revision": 1,
    "seller": "",
    "path": "direct",
    "components": [
     {
      "id": "cloud-usage",
      "kind": "provider_charge",
      "provider_payment_responsible": "sample-le-north",
      "seller_billable": false
     }
    ]
   },
   "payment_terms": {
    "state": "unavailable",
    "reason": "issuance_payment_terms_not_wired"
   }
  }
 ],
 "pricing": [
  {
   "contract": "sample-contract-01",
   "candidate": "focus-2027-01-candidate",
   "policy": "focus-2027-01-policy",
   "version": "1",
   "mode": "half_even",
   "currency": "USD",
   "cost_basis": "billed",
   "pricing_record": {
    "id": "focus-2027-01-policy",
    "number": 1,
    "digest": "796cb14d8434e11bc7f0d92f0dbb2b27d5ac39ad56fbd83522dc66da5f0d29b5"
   },
   "layers": [
    {
     "level": "default",
     "rules": [
      "pass"
     ],
     "types": [
      "pass_through"
     ]
    }
   ]
  }
 ],
 "accounts": {
  "rows": [
   {
    "id": "111122223333",
    "name": "",
    "provider": "sample-provider-01",
    "attribution": [],
    "attributed_in_period": false,
    "data": [
     {
      "period": "2027-01",
      "state": "received"
     }
    ],
    "charged": "yes",
    "charged_reason": "current_candidate",
    "candidates": [
     "focus-2027-01-candidate"
    ]
   },
   {
    "id": "sample-acct-01",
    "name": "Account 01 (sample)",
    "provider": null,
    "attribution": [
     {
      "via": "sample-unit-north-ops",
      "from": "2026-01-01",
      "until": null
     }
    ],
    "attributed_in_period": true,
    "data": [
     {
      "period": "2027-01",
      "state": "not_received"
     }
    ],
    "charged": "no",
    "charged_reason": "no_charge_link",
    "candidates": []
   },
   {
    "id": "sample-acct-02",
    "name": "Account 02 (sample)",
    "provider": null,
    "attribution": [
     {
      "via": "sample-unit-north-ops",
      "from": "2026-01-01",
      "until": "2026-10-01"
     },
     {
      "via": "sample-unit-north-data",
      "from": "2026-10-01",
      "until": null
     }
    ],
    "attributed_in_period": true,
    "data": [
     {
      "period": "2027-01",
      "state": "not_received"
     }
    ],
    "charged": "no",
    "charged_reason": "no_charge_link",
    "candidates": []
   },
   {
    "id": "sample-acct-03",
    "name": "Account 03 (sample)",
    "provider": null,
    "attribution": [
     {
      "via": "sample-unit-north-data",
      "from": "2026-01-01",
      "until": null
     }
    ],
    "attributed_in_period": true,
    "data": [
     {
      "period": "2027-01",
      "state": "not_received"
     }
    ],
    "charged": "no",
    "charged_reason": "no_charge_link",
    "candidates": []
   }
  ],
  "truncated": false
 },
 "account_scan": {
  "scanned": 9,
  "stopped": false,
  "budget": 2000
 },
 "charges": {
  "rows": [
   {
    "period": "2027-01",
    "run_closed": false,
    "status": "in_review",
    "charge": [
     {
      "currency": "USD",
      "amount": "6970.11"
     }
    ],
    "margin": [
     {
      "currency": "USD",
      "cost_basis": "billed",
      "charge": "6970.11",
      "cost": "6970.106949",
      "margin": "0.003051",
      "margin_percent": "0"
     }
    ],
    "waived": [],
    "contracts": [
     "sample-contract-01"
    ]
   }
  ],
  "truncated": false
 },
 "approvals": [
  {
   "id": "focus-2027-01-charge",
   "kind": "billing_result",
   "status": "pending",
   "amount": [
    {
     "currency": "USD",
     "amount": "6970.11"
    }
   ]
  }
 ],
 "invoices": {
  "state": "unavailable",
  "reason": "issuance_not_wired"
 },
 "inquiries": {
  "state": "unavailable",
  "reason": "cases_not_wired"
 },
 "omitted_sections": []
});
