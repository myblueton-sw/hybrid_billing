package demoload

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type demoWorkload struct {
	region, location, sku, category string
	cents, block                    int
}

var monthlyWorkloads = map[string]demoWorkload{
	"aws":        {"ap-northeast-2", "Seoul", "m7i.large", "Compute", 12, 1},
	"azure":      {"koreacentral", "Korea Central", "Standard_D4s_v5", "Compute", 24, 1},
	"gcp":        {"asia-northeast3", "Seoul", "n2-standard-4", "Compute", 21, 1},
	"oci":        {"ap-seoul-1", "Seoul", "Balanced-Volume", "Storage", 3, 1},
	"cloudflare": {"global", "Global", "Workers-Standard", "Compute", 3, 100000},
	"coreweave":  {"US-EAST-04", "US East", "H100-SXM", "Compute", 0, 1},
	"grafana":    {"prod-ap-northeast-0", "Asia Pacific", "Loki-Ingestion", "Management and Governance", 48, 1},
	"ibm":        {"jp-tok", "Tokyo", "bx2-4x16", "Compute", 22, 1},
	"magalu":     {"br-se1", "Brazil Southeast", "Object-Standard", "Storage", 2, 1},
	"vercel":     {"icn1", "Seoul", "Functions-Standard", "Compute", 6, 100000},
	"atlas":      {"AP_NORTHEAST_2", "Seoul", "M30", "Databases", 58, 1},
	"pinecone":   {"us-east-1", "US East", "Serverless-Read", "Databases", 82, 100000},
	"redis":      {"ap-northeast-2", "Seoul", "Pro-4GB", "Databases", 29, 1},
	"alibaba":    {"ap-northeast-2", "Seoul", "ecs.g7.large", "Compute", 14, 1},
	"huawei":     {"ap-southeast-3", "Singapore", "c7.large.2", "Compute", 9, 1},
	"nebius":     {"eu-north1", "Finland", "gpu-h100-sxm", "Compute", 275, 1},
	"ovh":        {"GRA11", "Gravelines", "b3-16", "Compute", 13, 1},
	"stackit":    {"eu01", "Germany", "Object-Standard", "Storage", 2, 1},
	"tencent":    {"ap-seoul", "Seoul", "S5.LARGE8", "Compute", 15, 1},
	"snowflake":  {"AWS_AP_NORTHEAST_2", "Seoul", "Warehouse-Medium", "Analytics", 260, 1},
	"databricks": {"ap-northeast-2", "Seoul", "Jobs-Compute", "Analytics", 17, 1},
}

func (p FocusProfile) operatingRow(month time.Time, day, lane int, fields []DemoField) []string {
	w := monthlyWorkloads[p.ID]
	credit := lane == 2
	if credit {
		lane = 0
	}
	team := []string{"checkout", "insights"}[lane]
	env := []string{"production", "staging"}[lane]
	project := team + "-" + env
	resource := project + "-" + p.ID + "-01"
	start := month.AddDate(0, 0, day-1)
	end := start.AddDate(0, 0, 1)
	seed := int(p.ID[0]) + len(p.ID)*7 + lane*13
	volume := 28 + ((day*13 + seed) % 19)
	if lane == 1 {
		volume = volume / 2
	}
	if start.Weekday() == time.Saturday || start.Weekday() == time.Sunday {
		volume = volume * 2 / 3
	}
	if month.Month() == time.February {
		if seed%3 == 0 {
			volume = volume * 3 / 4
		} else {
			volume = volume * 4 / 3
		}
	}
	if day == 14 && lane == 0 {
		volume *= 2
	}
	if p.ID == "coreweave" {
		start = start.Add(time.Duration(8+lane*10) * time.Hour)
		end = start.Add(time.Hour)
		volume = 1 << min(3, volume/14)
	}
	from, to := start.Format(time.RFC3339), end.Format(time.RFC3339)
	period := month.Format("2006-01")
	id := p.ID + "-" + period
	invoice := "INV-" + strings.ToUpper(id)
	customer := "Mirae Market"
	units := strconv.Itoa(volume * w.block)
	amount := Cents(volume * w.cents)
	price := Cents(w.cents)
	if w.block > 1 {
		price = fmt.Sprintf("0.%07d", w.cents)
	}
	tags := fmt.Sprintf(`{"application":"%s","environment":"%s","cost-center":"CC-%d"}`, team, env, 210+lane*20)
	label := p.Product + " · " + w.sku
	category := "Usage"
	if credit {
		category = "Credit"
		amount = "-4.50"
		label = "Service credit · " + p.Product
		units = ""
		price = ""
	}
	data := map[string]string{
		"BillingAccountId": p.Account(), "BillingAccountName": customer + " · " + p.Name, "BillingAccountType": "Account",
		"BillingCurrency": "USD", "PricingCurrency": "USD", "BillingPeriodStart": month.Format(time.RFC3339), "BillingPeriodEnd": month.AddDate(0, 1, 0).Format(time.RFC3339),
		"ChargePeriodStart": from, "ChargePeriodEnd": to, "ChargeDescription": label, "ChargeCategory": category, "ChargeFrequency": "Usage-Based", "PricingCategory": "Standard",
		"ConsumedQuantity": units, "ConsumedUnit": p.Unit, "PricingQuantity": units, "PricingUnit": p.Unit, "UsageQuantity": units, "UsageUnit": p.Unit,
		"ServiceName": p.Product, "ServiceCategory": w.category, "ServiceSubcategory": p.Product, "ServiceProviderName": p.Name, "ProviderName": p.Name, "PublisherName": p.Name,
		"HostProviderName": p.Name, "InvoiceIssuerName": p.Name, "InvoiceIssuer": p.Name, "InvoiceId": invoice, "InvoiceDetailId": fmt.Sprintf("%s-%02d-%d", invoice, day, lane),
		"ResourceId": p.Account() + "/" + project + "/" + resource, "ResourceType": p.Product, "ResourceName": resource,
		"SubAccountId": p.ID + "-" + project, "SubAccountName": project, "SubAccountType": "Project", "RegionId": w.region, "RegionName": w.location, "AvailabilityZone": w.region + []string{"a", "b"}[lane],
		"SkuId": w.sku, "SkuPriceId": w.sku + "-standard", "SkuMeter": p.Unit, "SkuPriceDetails": `{"tier":"standard"}`, "Tags": tags,
		"x_AccountId": p.Account(), "x_AccountName": customer, "x_AccountOwnerId": "ops-finance", "x_OwnerAccountID": p.Account(),
		"x_BillingAccountId": p.Account(), "x_BillingAccountName": customer, "x_OrganizationId": p.Account(), "x_OrganizationName": customer,
		"x_CustomerAccountId": p.Account(), "x_CustomerAccountName": customer, "x_CustomerId": p.Account(), "x_CustomerName": customer,
		"x_CloudId": "aws", "x_ClusterId": resource, "x_ClusterName": team + "-cluster", "x_ContainerId": resource, "x_ContainerName": project,
		"x_EnterpriseId": p.Account(), "x_EnterpriseName": customer, "x_ProductFamily": p.Product, "x_ServiceCategory": w.category,
		"x_CostAttribution": "calibrated_estimate", "x_Operation": "RunInstances", "x_ServiceCode": "AmazonEC2", "x_Discounts": "{}",
		"x_AtlasSku": w.sku, "x_SkuCategory": w.category, "x_BilledDateStart": from, "x_BilledDateEnd": to,
		"x_ServicePeriodStart": from, "x_ServicePeriodEnd": to, "x_ExportTime": end.Add(3 * time.Hour).Format(time.RFC3339), "x_UpdatedAt": to,
		"x_ProjectId": project, "x_ProjectName": project, "x_Project": `{"id":"` + project + `","name":"` + team + `"}`, "x_ProjectMetadata": tags,
		"x_Labels": tags, "x_ProjectLabels": tags, "x_SystemLabels": `{"machine":"` + w.sku + `"}`, "x_Tags": tags, "x_Credits": "[]", "x_UsageBasedDiscountIds": "[]",
		"x_Location": w.region, "x_ServiceId": p.ID, "x_SubscriptionInstanceId": resource, "x_CostType": "regular", "x_CostUnit": p.Unit,
		"x_ConsumptionModelDescription": "On demand", "x_ConsumptionModelId": "on-demand", "x_ServiceLevel": "Standard", "x_PricingCurrency": "USD",
		"x_PricingCurrencyRate": "1", "x_CurrencyConversionRate": "1", "x_BillingExchangeRate": "1", "x_BillingExchangeRateDate": from, "x_PricingBlockSize": "1",
		"x_PartnerCreditApplied": "false", "x_SkuIsCreditEligible": "true", "x_PartnerCreditRate": "0", "x_OfferCredit": "0", "x_DiscountQuantity": "0",
		"x_CostCenter": fmt.Sprintf("CC-%d", 210+20*lane), "x_SkuRegion": w.region, "x_ResourceGroupName": project, "x_ResourceType": p.Product,
		"x_PricingUnitDescription": p.Unit, "x_ServiceModel": "IaaS", "x_SkuDescription": label, "x_SkuDetails": w.sku, "x_PublisherCategory": "FirstParty",
		"x_SkuMeterName": p.Unit, "x_SkuMeterCategory": w.category, "x_SkuMeterSubcategory": p.Product, "x_SkuServiceFamily": w.category,
		"x_ComponentName": w.sku, "x_ComponentType": w.category, "x_SubproductName": p.Product, "x_ZoneName": team + ".example.invalid", "x_BillableMetricName": p.Unit,
		"x_ProductFamilyName": p.Product, "x_ProductCategoryName": w.category, "X_BillingItemName": p.Product, "X_CommodityName": w.sku, "X_InstanceID": resource,
		"X_BillingItemCode": p.ID, "X_CommodityCode": w.sku, "x_AmortizationClass": "OnDemand", "x_PricingSubcategory": "Standard",
		"x_BillingProfileName": customer, "x_InvoiceSectionName": team, "x_SkuPlanName": "Standard", "x_SkuOrderName": label, "x_SplitItem": project,
	}
	if p.ID == "tencent" {
		data["Tags"] = `[{"key":"application","value":"` + team + `"}]`
	}
	if credit {
		data["ChargeFrequency"] = "One-Time"
		data["InvoiceDetailId"] = invoice + "-credit"
		for _, key := range strings.Fields("PricingCategory ConsumedUnit PricingUnit UsageUnit SkuPriceId ResourceId ResourceName ResourceType SkuId SkuMeter SkuPriceDetails x_Operation") {
			data[key] = ""
		}
	}
	for _, key := range strings.Fields("BilledCost ContractedCost EffectiveCost ListCost PricingCurrencyEffectiveCost x_BilledCostInUsd x_ContractedCostInUsd x_EffectiveCostInUsd x_ListCostInUsd x_CostAtEffectivePriceDefault x_CostAtListConsumptionModel") {
		data[key] = amount
	}
	for _, key := range strings.Fields("ContractedUnitPrice ListUnitPrice PricingCurrencyContractedUnitPrice PricingCurrencyListUnitPrice x_EffectiveUnitPrice x_BilledUnitPrice x_PriceEffectivePriceDefault x_PriceListPriceConsumptionModel") {
		data[key] = price
	}
	if p.ID == "aws" && !credit && lane == 0 {
		data["PricingCategory"] = "Committed"
		data["CommitmentDiscountCategory"] = "Spend"
		data["CommitmentDiscountId"] = "sp-" + p.ID + "-annual"
		data["CommitmentDiscountName"] = "Checkout Compute"
		data["CommitmentDiscountType"] = "Compute Savings Plans"
		data["CommitmentDiscountStatus"] = "Used"
		data["CommitmentDiscountQuantity"] = units
		data["CommitmentDiscountUnit"] = p.Unit
		data["ListUnitPrice"] = "0.15"
		data["PricingCurrencyListUnitPrice"] = data["ListUnitPrice"]
		data["ListCost"] = Cents(volume * 15)
		data["x_Discounts"] = `{"SavingsPlan":"` + Cents(volume*3) + `"}`
	}

	row := make([]string, len(fields))
	for i, f := range fields {
		v, ok := data[f.Name]
		if !ok && f.Evidence == "extension" && strings.HasSuffix(f.Name, "Id") && !strings.Contains(f.Name, "Discount") && !strings.Contains(f.Name, "Trial") && !strings.Contains(f.Name, "Reseller") {
			v = fmt.Sprintf("%s-%s-%03d", p.ID, strings.TrimSuffix(strings.TrimPrefix(f.Name, "x_"), "Id"), seed)
		}
		if !strings.Contains(" "+p.empty+" ", " "+f.Name+" ") {
			row[i] = v
		}
	}
	return row
}

type SampleMonth struct {
	Days, Bytes int
	Rows        [][]string
}

func (p FocusProfile) SampleMonth(period string) (SampleMonth, error) {
	var out SampleMonth
	if period != "2025-11" && period != "2025-12" && period != "2026-01" && period != "2026-02" {
		return out, ErrDelivery
	}
	if _, ok := monthlyWorkloads[p.ID]; !ok {
		return out, ErrDelivery
	}
	start, err := time.Parse("2006-01", period)
	if err != nil {
		return out, err
	}
	out.Days = start.AddDate(0, 1, -1).Day()
	cols := p.Columns()
	lanes := 2
	if p.ID == "aws" {
		lanes++
	}
	for lane := 0; lane < lanes; lane++ {
		rows := make([][]string, 0, out.Days)
		for day := 1; day <= out.Days; day++ {
			if lane == 2 && day != 7 {
				continue
			}
			rows = append(rows, p.operatingRow(start, day, lane, cols))
		}
		buf, err := p.deliverPart(cols, rows)
		if err != nil {
			return out, err
		}
		decoded, err := p.readPart(buf, cols)
		if err != nil || len(decoded) != len(rows) {
			return out, ErrDelivery
		}
		out.Bytes += len(buf)
		out.Rows = append(out.Rows, decoded...)
	}
	return out, nil
}

func (p FocusProfile) Examples(period string) map[string]string {
	month, err := time.Parse("2006-01", period)
	if err != nil {
		return nil
	}
	fields := p.Fields()
	row := p.operatingRow(month, 1, 0, fields)
	examples := map[string]string{
		"ChargeClass": "Correction", "CommitmentDiscountCategory": "Spend", "CommitmentDiscountId": "plan-annual-01",
		"CommitmentDiscountID": "plan-annual-01", "CommitmentDiscountName": "Annual plan", "CommitmentDiscountQuantity": "12", "CommitmentDiscountStatus": "Used",
		"CommitmentDiscountType": "Reserved capacity", "CommitmentDiscountUnit": p.Unit, "CapacityReservationId": "capacity-01", "CapacityReservationStatus": "Used",
		"AllocatedMethodId": "traffic-share", "AllocatedResourceId": "service-01", "AllocatedResourceName": "checkout", "AllocatedTags": `{"team":"checkout"}`,
		"AllocatedMethodDetails": `{"basis":"requests"}`, "CommitmentProgramEligibilityDetails": `{"program":"annual"}`, "ContractApplied": `{"id":"contract-01"}`,
		"x_TrialId": "trial-01", "x_DiscountId": "plan-01", "x_DiscountName": "Volume discount", "x_ResellerId": "partner-01", "x_ResellerName": "Cloud Partner",
		"x_CostAllocationRuleName": "Traffic share", "x_CapacityPlan": "Dedicated", "ChargeSubcategory": "Usage", "x_SkuPartNumber": "PART-015",
	}
	result := map[string]string{}
	for i, f := range fields {
		if p.ID == "coreweave" && (strings.Contains(f.Name, "Cost") || strings.Contains(f.Name, "Price") || strings.Contains(f.Name, "Currency")) {
			continue
		}
		if v := row[i]; v != "" {
			result[f.Name] = v
		} else if v := examples[f.Name]; v != "" {
			result[f.Name] = v
		}
	}
	return result
}
