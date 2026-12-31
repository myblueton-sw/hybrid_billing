export const providerNames: Record<string, string> = {
  aws: "AWS",
  azure: "Microsoft Azure",
  gcp: "Google Cloud",
  oci: "Oracle Cloud (OCI)",
  cloudflare: "Cloudflare",
  coreweave: "CoreWeave",
  grafana: "Grafana Cloud",
  ibm: "IBM Cloud",
  magalu: "Magalu Cloud",
  vercel: "Vercel",
  atlas: "MongoDB Atlas",
  pinecone: "Pinecone",
  redis: "Redis Cloud",
  alibaba: "Alibaba Cloud",
  huawei: "Huawei Cloud",
  nebius: "Nebius",
  ovh: "OVHcloud",
  stackit: "STACKIT",
  tencent: "Tencent Cloud",
  snowflake: "Snowflake",
  databricks: "Databricks",
};

const profileNames: Record<string, string> = {
  azure: "Azure",
  atlas: "MongoDB",
  redis: "Redis",
  ovh: "OVHCloud",
};

export function providerProfileName(id: string) {
  return profileNames[id] ?? providerNames[id];
}
