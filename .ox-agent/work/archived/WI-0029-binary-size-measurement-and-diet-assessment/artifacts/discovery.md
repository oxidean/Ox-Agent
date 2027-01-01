# Discovery — WI-0029 binary size measurement

## Measurements (this build, linux/amd64)
- Dev build (no ldflags): 17,105,287 B (~16.3 MiB)
- Release build (-ldflags "-s -w"): 11,739,401 B (~11.2 MiB)
- Embedded assets: 940K (internal/assets/embedded — skills, schemas,
  workflows, pipelines; mostly text)
- go.mod deps: cobra+pflag, santhosh-tekuri/jsonschema/v6,
  fsnotify v1.10.1, yaml.v3, x/mod, x/sys (+mousetrap, x/text indirect)
  — all small, mainstream, no heavy frameworks.

## Prior context (WI-0011 brainstorm option F)
- Prior stripped size noted ~11.3MB; now 11.7MB (+0.4MB ≈ fsnotify).
- Brainstorm prior: "probably not worth it unless egregious";
  gzip-embed adds risk to materialization for ~3x on 940K;
  dep swaps (cobra→hand-rolled) high-effort/low-reward.

## Assessment direction
11.7MB stripped for Go+embed CLI is unremarkable (kubectl ~50MB,
hugo ~20MB). Diet candidates don't clear the cost/benefit bar.
Deliverable: measurement report; recommend documenting the figure
and closing the item unless future growth changes the picture.
