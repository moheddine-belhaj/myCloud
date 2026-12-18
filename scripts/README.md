# scripts

Operations scripts, run by hand against the cluster. CI checks them with `shellcheck`.

| Script | What | Docs |
|---|---|---|
| `tenant-isolation-test.sh` | Creates a throwaway tenant and proves the tenant guardrails from the inside: 23 network and 9 admission checks, a ✅/❌ table, exit 1 on any failure | [Troubleshooting/tenants.md](../Troubleshooting/tenants.md), section 8 |
