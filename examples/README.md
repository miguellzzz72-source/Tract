# Examples

Three common problems, each solved by a short Python file against a real Tract. You need Docker and nothing else.

```bash
docker compose run --rm wallet        # a digital wallet
docker compose run --rm marketplace   # a payment split between seller, platform and provider
docker compose run --rm pix           # a bank statement against the sales
```

The first run downloads the images. Every example checks its own result and fails if it is wrong, and the repository runs all three on every change and once a week.

| Example | What it shows |
|---|---|
| [`wallet.py`](wallet.py) | A repeated webhook that counts once, a hold that is captured in part, and twenty purchases at the same instant with money for seven |
| [`marketplace.py`](marketplace.py) | A split with a percentage, a fixed fee and the rest, without a cent left over, and the payout |
| [`pix.py`](pix.py) | Two sides with the same total and three things wrong between them |

[`tract.py`](tract.py) has the few HTTP calls they share. In your own code, use one of the [libraries](../sdk).

When you are done: `docker compose down -v`.

The keys in [`compose.yaml`](compose.yaml) are public and the server only answers on this machine. For a real one, see [`deploy/`](../deploy).

**Em português:** [Exemplos prontos](https://tractledger.pages.dev/docs/exemplos/).
