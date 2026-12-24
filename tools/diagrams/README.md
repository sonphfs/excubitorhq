# Architecture diagram generator

`generate.py` writes the architecture diagrams in `docs/diagrams/` from the specifications in `specs.py`.

| Diagram | Used in |
| --- | --- |
| `overview` | [README.md](../../README.md), [design-highlights.md](../../docs/design-highlights.md) |
| `integration-model` | [README.md](../../README.md), [integrations.md](../../docs/integrations.md), [design-highlights.md](../../docs/design-highlights.md) |
| `alert-journey` | [design-highlights.md](../../docs/design-highlights.md) |
| `failure-modes` | [design-highlights.md](../../docs/design-highlights.md) |
| `system-context` | [system-analysis.md](../../system-analysis.md) |
| `architecture` | [README.md](../../README.md), [system-analysis.md](../../system-analysis.md), [design-highlights.md](../../docs/design-highlights.md) |
| `deployment-profiles` | [system-analysis.md](../../system-analysis.md), [design-highlights.md](../../docs/design-highlights.md) |
| `trust-boundaries` | [threat-model.md](../../docs/threat-model.md) |
| `documentation-map` | [README.md](../../README.md) |
| `alert-group-states`, `notification-states` | [system-analysis.md](../../system-analysis.md) |
| `escalation-flow` | [escalation-decision-table.md](../../docs/specs/escalation-decision-table.md) |
| `secret-storage` | [ADR-0020](../../docs/adr/0020-secret-and-token-management.md) |
| `package-dependencies` | [ADR-0015](../../docs/adr/0015-package-structure-and-dependency-rules.md) |
| `schema-overview`, `schema-identity`, `schema-oncall`, `schema-alerting`, `schema-notification` | [schema-v0.md](../../docs/design/schema-v0.md) |

Each diagram is written in two formats from the same geometry:

- `<name>.drawio`: the editable source. Open it in [draw.io](https://www.drawio.com/) to inspect or rearrange it.
- `<name>.svg`: the image embedded in the documents. It is drawn by the script, so draw.io does not need to be installed to rebuild it.

## Rebuild

```bash
python3 tools/diagrams/generate.py
```

The script needs only the Python standard library.

## Change a diagram

Edit `specs.py`, not the generated files: a manual edit to a `.drawio` or `.svg` file is overwritten on the next run. A node is `(id, kind, x, y, width, height, label)`. An edge lists its absolute points, including the start and end points on the node borders.

The content of every diagram follows the design documents. When a design decision changes, update the ADR first, then `specs.py`, then rebuild.

## Schema diagrams

The five `schema-*` diagrams are not written by hand. `erd.py` reads `docs/design/schema-v0.sql` on every run and takes the tables, columns, primary keys and foreign keys from it, so the diagrams cannot drift from the SQL. Only the placement is in `erd.py`: which tables each diagram shows, in which column. The script stops if a table is not placed in any detailed diagram or if a foreign key points to a table that the diagram does not show.

After a change to `schema-v0.sql`, rebuild. To move a table, edit `LAYOUTS` in `erd.py`.

## Translations

Labels in `specs.py` are English. When the file `labels.vi.json` is present next to the script, the generator also writes `<name>.vi.drawio` and `<name>.vi.svg`, and stops if a label has no translation. That file and the translated outputs are local only and are not committed.
