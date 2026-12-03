import { shareText } from "./distribution";
import {
  dimensionLabel,
  gapGroups,
  reasonLabel,
  stepRanges,
  supportTotal,
  supportedValues,
} from "./support";
import type { SupportGapKind, SupportTableView } from "./types";

interface SupportViewProps {
  support: SupportTableView | null;
}

export function SupportBar({ support }: { support: SupportTableView }) {
  const total = Math.max(1, supportTotal(support));
  return (
    <div className="support-bar" aria-hidden="true">
      <span
        className="support-bar-supported"
        style={{ width: `${(support.supported_count / total) * 100}%` }}
      />
      <span
        className="support-bar-open"
        style={{ width: `${(support.open_count / total) * 100}%` }}
      />
      <span
        className="support-bar-structural"
        style={{ width: `${(support.structural_count / total) * 100}%` }}
      />
    </div>
  );
}

function GapGroups({ support, bucket }: { support: SupportTableView; bucket: SupportGapKind }) {
  return (
    <>
      {gapGroups(support, bucket).map(({ dimension, rows }) => (
        <div className="support-group" key={dimension.dimension}>
          <h4>{dimensionLabel(dimension.dimension)}</h4>
          {rows.map((item) => (
            <div className="support-row" key={`${item.value}|${item.reason_code ?? ""}`}>
              <span className="support-value" title={item.value}>
                {item.value}
              </span>
              <span className="support-steps">steps {stepRanges(item.steps)}</span>
              <span className={`support-reason ${bucket}`}>{reasonLabel(item.reason_code)}</span>
            </div>
          ))}
        </div>
      ))}
    </>
  );
}

export function SupportView({ support }: SupportViewProps) {
  if (support === null) {
    return (
      <section className="support">
        <p className="empty">Loading support table…</p>
      </section>
    );
  }
  if (!support.available) {
    return (
      <section className="support">
        <h2>Support table</h2>
        <p className="empty">
          {support.reason ?? "The support table is unavailable for this input."}
        </p>
      </section>
    );
  }

  const total = supportTotal(support);
  return (
    <section className="support">
      <header className="support-head">
        <h2>Support table</h2>
        <span className="support-summary">
          {support.supported_count} / {total} cells supported ·{" "}
          {shareText(support.supported_count, total)}
        </span>
        {support.implementation_scope === null ? null : (
          <span className="support-scope">scope {support.implementation_scope}</span>
        )}
      </header>

      <SupportBar support={support} />
      <div className="support-legend">
        <span className="supported">{support.supported_count} supported</span>
        <span className="open">{support.open_count} open gaps</span>
        <span className="structural">{support.structural_count} not expected to support</span>
      </div>
      <p className="support-note">
        One cell is one dimension value at one task reasoning step count. The review matrix reads
        only the supported cells, so an unsupported value is absent from review coverage.
      </p>
      <p className="support-path">{support.path}</p>

      {support.open_count === 0 ? null : (
        <section className="support-gaps open">
          <h3>
            Open gaps <span>{support.open_count}</span>
          </h3>
          <p className="support-note">
            The constructor produced no valid construction, or the search budget is undecided at
            that cell. These cells can still close.
          </p>
          <GapGroups support={support} bucket="open" />
        </section>
      )}

      {support.structural_count === 0 ? null : (
        <section className="support-gaps structural">
          <h3>
            Not expected to support <span>{support.structural_count}</span>
          </h3>
          <p className="support-note">
            The reason is structural, so the cell cannot be supported by definition. The reason
            codes are defined in the support-table contract.
          </p>
          <GapGroups support={support} bucket="structural" />
        </section>
      )}

      <details className="support-supported">
        <summary>
          Supported cells <span>{support.supported_count}</span>
        </summary>
        {support.dimensions.map((dimension) => {
          const values = supportedValues(dimension);
          if (values.length === 0) return null;
          return (
            <div className="support-group" key={dimension.dimension}>
              <h4>{dimensionLabel(dimension.dimension)}</h4>
              {values.map((value) => (
                <div className="support-row" key={value.value}>
                  <span className="support-value" title={value.value}>
                    {value.value}
                  </span>
                  <span className="support-steps">steps {stepRanges(value.steps)}</span>
                </div>
              ))}
            </div>
          );
        })}
      </details>
    </section>
  );
}

export function SupportCoverageCard({
  support,
  onOpen,
}: {
  support: SupportTableView | null;
  onOpen: () => void;
}) {
  if (support === null || !support.available) return null;
  const total = supportTotal(support);
  return (
    <section className="distribution-section support-coverage">
      <header className="distribution-section-head">
        <h3>Support coverage</h3>
        <span className="distribution-note">from the run's support table</span>
      </header>
      <div className="support-coverage-count">
        {support.supported_count} / {total} cells supported ·{" "}
        {shareText(support.supported_count, total)}
      </div>
      <SupportBar support={support} />
      <div className="support-legend compact">
        <span className="supported">{support.supported_count} supported</span>
        <span className="open">{support.open_count} open</span>
        <span className="structural">{support.structural_count} not expected</span>
      </div>
      <button type="button" className="support-coverage-open" onClick={onOpen}>
        Open support table
      </button>
    </section>
  );
}
