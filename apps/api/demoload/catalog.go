package demoload

type DemoProvider struct {
	ID, Name, Publisher, Issuer, Short string
	discount                           int64
	regions                            [][2]string
	services                           []demoService
	support                            demoSKU
	supportName                        string
}

type DemoCustomer struct {
	ID, Name, Profile, Contract, Markup string
	Existing                            bool
}

type DemoAccount struct {
	Key, Customer, Provider, ID, Name, Sub, SubName string
	Primary, Connected                              bool
	base, growth                                    int64
}

type demoService struct {
	name, category, unit, short string
	weight                      int
	skus                        []demoSKU
}

type demoSKU struct {
	id, label string
	price     int64
}

const (
	DatasetVersion = "hb-demo-multicloud-1"
	datasetSeed    = 4890001
	northCustomer  = "sample-le-north"
)

var demoProviders = []DemoProvider{
	{ID: "sample-provider-01", Name: "AWS", Publisher: "AWS", Issuer: "AWS", Short: "aws", discount: 3,
		regions: [][2]string{{"us-east-1", "US East (N. Virginia)"}, {"ap-northeast-2", "Asia Pacific (Seoul)"}, {"eu-west-1", "Europe (Ireland)"}},
		services: []demoService{
			{"Amazon Elastic Compute Cloud", "Compute", "Hours", "ec2", 30, []demoSKU{{"m6i.large", "m6i.large", 960}, {"m6i.xlarge", "m6i.xlarge", 1920}, {"c6g.2xlarge", "c6g.2xlarge", 2720}}},
			{"Amazon Elastic Kubernetes Service", "Compute", "Hours", "eks", 6, []demoSKU{{"cluster", "cluster hour", 1000}}},
			{"Amazon Simple Storage Service", "Storage", "GB-Mo", "s3", 12, []demoSKU{{"standard", "S3 Standard", 230}, {"ia", "S3 Standard-IA", 125}}},
			{"Amazon Elastic Block Store", "Storage", "GB-Mo", "ebs", 8, []demoSKU{{"gp3", "gp3 volume", 800}}},
			{"Amazon Relational Database Service", "Databases", "Hours", "rds", 16, []demoSKU{{"db.r6g.large", "db.r6g.large", 2250}, {"db.m6i.xlarge", "db.m6i.xlarge", 3420}}},
			{"Amazon DynamoDB", "Databases", "WriteRequestUnits", "ddb", 4, []demoSKU{{"wru", "on-demand write units (millions)", 12500}}},
			{"Amazon CloudFront", "Networking", "GB", "cf", 7, []demoSKU{{"out", "data transfer out", 850}}},
			{"AWS Data Transfer", "Networking", "GB", "dt", 8, []demoSKU{{"inter-region", "inter-region transfer", 200}, {"out", "internet egress", 900}}},
			{"Amazon Athena", "Analytics", "TB", "athena", 3, []demoSKU{{"scan", "data scanned", 50000}}},
		},
		supportName: "AWS Support (Business)", support: demoSKU{"support-business", "Business support plan", 0}},
	{ID: "sample-provider-02", Name: "Microsoft Azure", Publisher: "Microsoft", Issuer: "Microsoft", Short: "azure", discount: 5,
		regions: [][2]string{{"koreacentral", "Korea Central"}, {"eastus", "East US"}, {"westeurope", "West Europe"}},
		services: []demoService{
			{"Virtual Machines", "Compute", "Hours", "vm", 30, []demoSKU{{"d4s-v5", "D4s v5", 1920}, {"e8s-v5", "E8s v5", 5040}, {"b2ms", "B2ms", 832}}},
			{"Azure Kubernetes Service", "Compute", "Hours", "aks", 6, []demoSKU{{"standard", "Standard tier cluster", 1000}}},
			{"Storage", "Storage", "GB/Month", "storage", 12, []demoSKU{{"hot-lrs", "Hot LRS", 208}, {"premium-ssd", "Premium SSD", 1350}}},
			{"Azure SQL Database", "Databases", "vCore Hours", "sql", 16, []demoSKU{{"gp-gen5", "General Purpose Gen5", 2520}}},
			{"Azure Cosmos DB", "Databases", "100 RU/s Hours", "cosmos", 5, []demoSKU{{"provisioned", "provisioned throughput", 80}}},
			{"Bandwidth", "Networking", "GB", "bandwidth", 8, []demoSKU{{"egress", "internet egress", 870}}},
			{"Azure Front Door", "Networking", "GB", "afd", 4, []demoSKU{{"standard", "Standard data transfer", 830}}},
			{"Azure Monitor", "Management and Governance", "GB", "monitor", 4, []demoSKU{{"logs", "log data ingestion", 23000}}},
		},
		supportName: "Azure Support (Standard)", support: demoSKU{"support-standard", "Standard support plan", 0}},
	{ID: "sample-provider-03", Name: "Google Cloud", Publisher: "Google", Issuer: "Google", Short: "gcp", discount: 4,
		regions: [][2]string{{"asia-northeast3", "Seoul"}, {"us-central1", "Iowa"}, {"europe-west1", "Belgium"}},
		services: []demoService{
			{"Compute Engine", "Compute", "Hours", "gce", 30, []demoSKU{{"n2-standard-4", "N2 standard 4", 1942}, {"e2-standard-2", "E2 standard 2", 670}, {"c3-standard-8", "C3 standard 8", 4180}}},
			{"Google Kubernetes Engine", "Compute", "Hours", "gke", 6, []demoSKU{{"cluster", "cluster management", 1000}}},
			{"Cloud Storage", "Storage", "GiB-Months", "gcs", 12, []demoSKU{{"standard", "Standard storage", 200}, {"nearline", "Nearline storage", 100}}},
			{"Cloud SQL", "Databases", "Hours", "sql", 14, []demoSKU{{"pg-4vcpu", "PostgreSQL 4 vCPU", 2730}}},
			{"BigQuery", "Analytics", "TiB", "bq", 8, []demoSKU{{"analysis", "on-demand analysis", 62500}}},
			{"Cloud CDN", "Networking", "GiB", "cdn", 5, []demoSKU{{"egress", "cache egress", 800}}},
			{"Networking", "Networking", "GiB", "net", 7, []demoSKU{{"egress", "internet egress", 1200}}},
		},
		supportName: "Google Cloud Customer Care (Enhanced)", support: demoSKU{"care-enhanced", "Enhanced Support", 0}},
	{ID: "sample-provider-04", Name: "VMware vSphere (on-premises)", Publisher: "VMware", Issuer: "Synthetic data center operator", Short: "vsphere", discount: 0,
		regions: [][2]string{{"onprem-seoul-1", "Seoul data center 1 (on-premises)"}, {"onprem-busan-1", "Busan data center 1 (on-premises)"}},
		services: []demoService{
			{"vSphere Compute", "Compute", "vCPU-Hours", "vcpu", 30, []demoSKU{{"vcpu-std", "standard vCPU", 350}, {"vcpu-hp", "high-performance vCPU", 520}}},
			{"vSphere Memory", "Compute", "GB-Hours", "mem", 14, []demoSKU{{"ram", "memory", 45}}},
			{"vSAN Storage", "Storage", "GB-Months", "vsan", 14, []demoSKU{{"all-flash", "all-flash capacity", 600}}},
			{"Backup Storage", "Storage", "GB-Months", "backup", 6, []demoSKU{{"retained", "retained backup capacity", 300}}},
			{"NSX Networking", "Networking", "GB", "nsx", 6, []demoSKU{{"east-west", "routed traffic", 200}}},
			{"Database Hosting", "Databases", "Hours", "db", 10, []demoSKU{{"pg-medium", "PostgreSQL medium", 1200}}},
		},
		supportName: "VMware Support Subscription", support: demoSKU{"support-production", "Production support", 0}},
}

var demoCustomers = []DemoCustomer{
	{ID: northCustomer, Name: "North (sample)", Profile: "sample-profile-north", Contract: "sample-contract-01", Existing: true},
	{ID: "demo-retail", Name: "Demo Retail Co. (synthetic)", Profile: "demo-retail-profile", Contract: "demo-contract-retail", Markup: "0.08"},
	{ID: "demo-fintech", Name: "Demo Fintech Ltd. (synthetic)", Profile: "demo-fintech-profile", Contract: "demo-contract-fintech", Markup: "0.12"},
	{ID: "demo-media", Name: "Demo Media Group (synthetic)", Profile: "demo-media-profile", Contract: "demo-contract-media", Markup: "0.1"},
}

var demoAccounts = []DemoAccount{
	{Key: "north-aws", Customer: northCustomer, Provider: "sample-provider-01", ID: syntheticAccount, Name: "North production (synthetic)", Sub: syntheticAccount, SubName: "north-prod (synthetic)", Primary: true, Connected: true, base: 6200, growth: 4},
	{Key: "north-azure", Customer: northCustomer, Provider: "sample-provider-02", ID: "synthetic-ea-north-01", Name: "North enterprise agreement (synthetic)", Sub: "synthetic-sub-north-analytics", SubName: "north-analytics (synthetic)", base: 3400, growth: 2},
	{Key: "retail-aws", Customer: "demo-retail", Provider: "sample-provider-01", ID: "444455556666", Name: "Demo Retail web (synthetic)", Sub: "444455556666", SubName: "retail-web-prod (synthetic)", base: 17800, growth: 6},
	{Key: "retail-gcp", Customer: "demo-retail", Provider: "sample-provider-03", ID: "0SYNTH-RETAIL-000001", Name: "Demo Retail data (synthetic)", Sub: "synthetic-retail-data", SubName: "retail-data (synthetic)", Primary: true, base: 7400, growth: 3},
	{Key: "fintech-azure", Customer: "demo-fintech", Provider: "sample-provider-02", ID: "synthetic-ea-fintech-01", Name: "Demo Fintech platform (synthetic)", Sub: "synthetic-sub-fintech-core", SubName: "fintech-core (synthetic)", Primary: true, base: 25600, growth: 5},
	{Key: "fintech-vsphere", Customer: "demo-fintech", Provider: "sample-provider-04", ID: "vsphere-synthetic-fintech-dc1", Name: "Demo Fintech private cloud (synthetic)", Sub: "synthetic-cluster-fintech-a", SubName: "cluster-a (synthetic)", base: 9100, growth: 1},
	{Key: "fintech-aws", Customer: "demo-fintech", Provider: "sample-provider-01", ID: "777788889999", Name: "Demo Fintech sandbox (synthetic)", Sub: "777788889999", SubName: "fintech-sandbox (synthetic)", base: 3900, growth: 8},
	{Key: "media-gcp", Customer: "demo-media", Provider: "sample-provider-03", ID: "0SYNTH-MEDIA0-000002", Name: "Demo Media streaming (synthetic)", Sub: "synthetic-media-stream", SubName: "media-stream (synthetic)", base: 29800, growth: 7},
	{Key: "media-vsphere", Customer: "demo-media", Provider: "sample-provider-04", ID: "vsphere-synthetic-media-dc2", Name: "Demo Media render farm (synthetic)", Sub: "synthetic-cluster-media-b", SubName: "cluster-b (synthetic)", Primary: true, base: 11800, growth: 0},
}

func DemoProviders() []DemoProvider { return append([]DemoProvider(nil), demoProviders...) }

func DemoCustomers() []DemoCustomer { return append([]DemoCustomer(nil), demoCustomers...) }

func DemoAccounts() []DemoAccount { return append([]DemoAccount(nil), demoAccounts...) }

func providerOf(id string) DemoProvider {
	if id == oracleProvider.ID {
		return oracleProvider
	}
	for _, p := range demoProviders {
		if p.ID == id {
			return p
		}
	}
	return DemoProvider{}
}

func customerOf(id string) DemoCustomer {
	for _, c := range demoCustomers {
		if c.ID == id {
			return c
		}
	}
	return DemoCustomer{}
}
