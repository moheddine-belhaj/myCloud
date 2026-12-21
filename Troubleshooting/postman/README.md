# postman

Postman collections for testing in the cluster.

| File | Tests |
|---|---|
| `mycloud-deploy-api.postman_collection.json` | M7 end to end through Traefik: login (with 2FA), deploy-api basics and validation, a real deploy whose page shows a secret from Vault, a redeploy that keeps it, one that changes it, delete, logout |

Setup:
1. Run `k -n kube-system port-forward svc/traefik 8000:80`.
2. Import the file into the Postman **desktop** app (the web version can't set the `Host` header).
3. In Collection → Variables, fill the **Current value** column only (it stays on your machine): `email`,
   `password`, and with 2FA `totpCode` right before the run.
4. Run collection → Run. The "Wait" requests retry every 15 s, which only works in the Collection Runner.

Expected results and what to do when a step fails: `Troubleshooting/deployer.md` §4 and §5.
