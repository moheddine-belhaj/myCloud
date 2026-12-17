# charts

Helm charts I write myself.

- `service/` – the generic chart used by every Go service (values in `deploy/services/`).
- `redis/` – Redis for the rate-limit counters (values in `deploy/data/redis/`).
- `tenant-base/` – the guardrails of one tenant app: namespace, quota, limits, network policies, rate limit (M6). One release per tenant app, in Argo CD project `tenant-system`.
