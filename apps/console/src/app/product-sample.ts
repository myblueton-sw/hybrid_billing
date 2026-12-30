const catalogs = [
  [
    "AWS",
    "ap-northeast-2",
    "Amazon EC2|Amazon RDS|Amazon S3|Amazon EKS|AWS Lambda|Amazon EBS|Amazon CloudFront|Amazon Redshift|Amazon ElastiCache|NAT Gateway",
  ],
  [
    "Azure",
    "koreacentral",
    "Virtual Machines|Azure SQL Database|Blob Storage|Azure Kubernetes Service|Azure Functions|Managed Disks|Azure Front Door|Synapse Analytics|Azure Cache for Redis|NAT Gateway",
  ],
  [
    "GCP",
    "asia-northeast3",
    "Compute Engine|Cloud SQL|Cloud Storage|Google Kubernetes Engine|Cloud Run|Persistent Disk|Cloud CDN|BigQuery|Memorystore|Cloud NAT",
  ],
  [
    "OCI",
    "ap-seoul-1",
    "Compute|Autonomous Database|Object Storage|Kubernetes Engine|Functions|Block Volume|Data Transfer|Data Flow|Cache|Load Balancer",
  ],
  [
    "Alibaba",
    "ap-northeast-2",
    "Elastic Compute Service|ApsaraDB RDS|Object Storage Service|Container Service|Function Compute|Block Storage|CDN|MaxCompute|Tair|NAT Gateway",
  ],
  [
    "VMware",
    "seoul-dc1",
    "vSphere Compute|Data Services Manager|vSAN Capacity|Tanzu Kubernetes|Cloud Director|vSAN Storage|NSX Traffic|Aria Operations|vSphere Memory|NSX Load Balancer",
  ],
];
const companies = [
  "Electronics",
  "Semiconductor",
  "Mobility",
  "Finance",
  "Cloud",
  "Construction",
  "Biologics",
  "Display",
  "Logistics",
  "Retail",
];
const units = [
  "Hours",
  "Hours",
  "GB-Day",
  "Hours",
  "Requests",
  "GB-Day",
  "GB",
  "Units",
  "GB-Hours",
  "Hours",
];
export function productSample() {
  const rows = [
    "ProviderName,SubAccountName,ResourceId,ServiceName,SkuId,RegionId,PricingUnit,BillingCurrency,ChargePeriodStart,ChargePeriodEnd,PricingCategory,PricingQuantity,x_BilledUnitPrice,BilledCost,x_RedundantQuantity,x_AlternativeUnitPrice",
  ];
  const date = (i: number) =>
    new Date(Date.UTC(2026, 6, 1 + i)).toISOString().slice(0, 19) + "Z";
  const usd = (n: number) => (n / 1000).toFixed(3);
  catalogs.forEach(([provider, region, names], p) => {
    names.split("|").forEach((service, s) => {
      for (let a = 0; a < 2; a++) {
        const affiliate = companies[(p * 3 + s + a * 4) % 10];
        const price = [680, 520, 12, 220, 1, 15, 80, 360, 25, 95][s];
        for (let d = 0; d < 92; d++) {
          const covered = a === 1 && s < 2 && (s === 1 || d < 62);
          const spike = p === 0 && s === 2 && d >= 75 && d <= 78;
          const base = [
            8400, 5200, 115000, 4200, 240000, 46000, 7300, 1900, 21000, 5600,
          ][s];
          const usage = Math.round(
            base *
              [1, 0.77, 0.55, 0.35, 0.29, 0.22][p] *
              (a ? 0.65 : 1) *
              (1 +
                d * 0.002 +
                (d % 7 >= 4 && d % 7 <= 5 ? -0.18 : 0) +
                Math.sin(d * 2 + p + s) * 0.035) *
              (spike ? 6 : 1),
          );
          const rate = covered ? Math.floor(price * 0.7) : price;
          const waste = Math.floor(
            usage * (s === 1 ? 0 : (4 + ((s + p + a) % 9)) / 100),
          );
          const alt =
            s === 4 ? price : Math.round(price * (0.72 + ((p + s) % 6) * 0.03));
          rows.push(
            [
              provider,
              affiliate,
              "HN-" + p + "-" + s + "-" + a,
              service,
              provider + "-" + s + "-01",
              region,
              units[s],
              "USD",
              date(d),
              date(d + 1),
              covered ? "Committed" : "Standard",
              usage,
              usd(rate),
              usd(usage * rate),
              covered ? "" : waste,
              covered ? "" : usd(alt),
            ].join(","),
          );
        }
      }
    });
  });
  return rows.join("\n") + "\n";
}
