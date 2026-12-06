# OpenKora CLI (`openkora`)

Zero-dependency CLI for scaffolding, building, packaging (`.okp`), and verifying OpenKora EMR plugins.

## Install

```bash
go install github.com/legendaryA3/openkora-cli/cmd/openkora@latest
```

## Commands

```bash
# Interactive archetype wizard
openkora plugin init

# Non-interactive full-stack plugin
openkora plugin init acme.pharmacy \
  --name "Acme Pharmacy" \
  --template full-stack \
  --menu sidebar.inventory \
  --slots patients.row.actions \
  --subscribe patient.created

# Build Go Wasm backend + Vite Module Federation frontend
openkora plugin build ./pharmacy

# Pack into a SHA-256 verified .okp archive
openkora plugin pack ./pharmacy

# Inspect & verify .okp integrity
openkora plugin verify ./pharmacy/dist/acme.pharmacy-1.0.0.okp
```
