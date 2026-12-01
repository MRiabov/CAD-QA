import type { LedgerPage } from "./types";

export interface LedgerColumn {
  key: string;
  label: string;
}

interface LedgerViewProps {
  title: string;
  description: string;
  page: LedgerPage<Record<string, unknown>> | null;
  columns: LedgerColumn[];
  offset: number;
  limit: number;
  onPage: (offset: number) => void;
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined) return "—";
  if (Array.isArray(value)) return value.length === 0 ? "—" : value.join(", ");
  if (typeof value === "boolean") return value ? "yes" : "no";
  if (typeof value === "object") return JSON.stringify(value);
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "bigint") return String(value);
  return "";
}

export function LedgerView({
  title,
  description,
  page,
  columns,
  offset,
  limit,
  onPage,
}: LedgerViewProps) {
  const first = page === null || page.total === 0 ? 0 : offset + 1;
  const last = page === null ? 0 : offset + page.rows.length;

  return (
    <section className="ledger-view">
      <header className="ledger-header">
        <h2>{title}</h2>
        <p className="meta">{description}</p>
        {page === null || !page.summary ? null : <p className="meta">{page.summary}</p>}
        {page === null ? null : (
          <p className="meta">
            {page.available
              ? `${page.total} rows · ${page.path}`
              : `${page.reason ?? "ledger unavailable"} (${page.path || "no path"})`}
          </p>
        )}
      </header>
      {page === null ? (
        <p className="empty">Loading…</p>
      ) : page.available ? (
        <div className="ledger-table-wrap">
          <table className="ledger-table">
            <thead>
              <tr>
                {columns.map((column) => (
                  <th key={column.key}>{column.label}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {page.rows.map((row, index) => (
                <tr key={typeof row.ledger_id === "string" ? row.ledger_id : index}>
                  {columns.map((column) => (
                    <td key={column.key}>{formatValue(row[column.key])}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="empty">No ledger was found at this path.</p>
      )}
      <div className="pager">
        <button
          type="button"
          disabled={offset <= 0}
          onClick={() => onPage(Math.max(0, offset - limit))}
        >
          Prev
        </button>
        <span>
          {first}–{last} of {page?.total ?? 0}
        </span>
        <button
          type="button"
          disabled={page === null || offset + limit >= page.total}
          onClick={() => onPage(offset + limit)}
        >
          Next
        </button>
      </div>
    </section>
  );
}
