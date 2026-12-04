import { useEffect, useRef, useState } from "react";
import type { ClueMatch, Presence, TaskQuery } from "./api";
import type { Facets } from "./types";

interface FiltersPanelProps {
  facets: Facets | null;
  query: TaskQuery;
  gold: boolean;
  onChange: (query: TaskQuery) => void;
}

function toggleValue(values: string[], value: string): string[] {
  return values.includes(value) ? values.filter((item) => item !== value) : [...values, value];
}

function activeFilterCount(query: TaskQuery): number {
  return (
    query.splits.length +
    query.subsets.length +
    query.targetCategories.length +
    query.answerMeanings.length +
    query.answerFormats.length +
    query.clueTypes.length +
    query.clueOperations.length +
    query.clueKinds.length +
    query.cluePredicates.length +
    query.steps.length +
    query.reviewStates.length +
    query.programFamilies.length +
    query.stateScopes.length +
    (query.clueCountMin ? 1 : 0) +
    (query.clueCountMax ? 1 : 0) +
    (query.geometryRequired ? 1 : 0) +
    (query.evalTraces ? 1 : 0) +
    query.runs.length +
    query.harnesses.length +
    (query.possibleAnswerMin ? 1 : 0) +
    (query.possibleAnswerMax ? 1 : 0)
  );
}

function clearedFilters(query: TaskQuery): TaskQuery {
  return {
    ...query,
    offset: 0,
    splits: [],
    subsets: [],
    targetCategories: [],
    answerMeanings: [],
    answerFormats: [],
    clueTypes: [],
    clueOperations: [],
    clueKinds: [],
    cluePredicates: [],
    clueMatch: "any",
    clueCountMin: "",
    clueCountMax: "",
    steps: [],
    reviewStates: [],
    programFamilies: [],
    geometryRequired: "",
    evalTraces: "",
    runs: [],
    harnesses: [],
    possibleAnswerMin: "",
    possibleAnswerMax: "",
    stateScopes: [],
  };
}

function CheckList({
  values,
  selected,
  onToggle,
}: {
  values: string[];
  selected: string[];
  onToggle: (value: string) => void;
}) {
  return (
    <div className="filter-checks">
      {values.map((value) => (
        <label key={value} className="filter-check">
          <input
            type="checkbox"
            checked={selected.includes(value)}
            onChange={() => onToggle(value)}
          />
          <span>{value.replaceAll("_", " ")}</span>
        </label>
      ))}
    </div>
  );
}

function CheckGroup({
  label,
  values,
  selected,
  onToggle,
}: {
  label: string;
  values: string[];
  selected: string[];
  onToggle: (value: string) => void;
}) {
  if (values.length === 0) return null;
  return (
    <fieldset className="filter-group">
      <legend>{label}</legend>
      <CheckList values={values} selected={selected} onToggle={onToggle} />
    </fieldset>
  );
}

function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
}) {
  return (
    <div className="filter-choice">
      <span>{label}</span>
      <div className="filter-choice-buttons">
        {options.map((option) => (
          <button
            key={option.value}
            type="button"
            className={option.value === value ? "active" : ""}
            onClick={() => onChange(option.value)}
          >
            {option.label}
          </button>
        ))}
      </div>
    </div>
  );
}

function SelectOne({
  label,
  value,
  values,
  onChange,
}: {
  label: string;
  value: string;
  values: string[];
  onChange: (value: string) => void;
}) {
  if (values.length === 0) return null;
  return (
    <label className="filter-select">
      <span>{label}</span>
      <select value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">All</option>
        {values.map((item) => (
          <option key={item} value={item}>
            {item}
          </option>
        ))}
      </select>
    </label>
  );
}

function RangeFields({
  label,
  min,
  max,
  onMin,
  onMax,
}: {
  label: string;
  min: string;
  max: string;
  onMin: (value: string) => void;
  onMax: (value: string) => void;
}) {
  const digits = (value: string) => value.replace(/\D/g, "");
  return (
    <div className="filter-range">
      <span>{label}</span>
      <input
        type="number"
        min="0"
        placeholder="min"
        value={min}
        onChange={(event) => onMin(digits(event.target.value))}
      />
      <span>–</span>
      <input
        type="number"
        min="0"
        placeholder="max"
        value={max}
        onChange={(event) => onMax(digits(event.target.value))}
      />
    </div>
  );
}

export function FiltersPanel({ facets, query, gold, onChange }: FiltersPanelProps) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onPointer = (event: MouseEvent) => {
      if (root.current !== null && !root.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    window.addEventListener("mousedown", onPointer);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("mousedown", onPointer);
      window.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const set = (patch: Partial<TaskQuery>) => onChange({ ...query, ...patch, offset: 0 });
  const count = activeFilterCount(query);
  const clueTypes = facets?.clue_types ?? [];
  const steps = (facets?.steps ?? []).map(String);
  const runs = facets?.eval_runs ?? [];
  const harnesses = [...new Set(runs.map((run) => run.mode))].sort();

  return (
    <div className="filters-menu" ref={root}>
      <button
        type="button"
        className={`filters-trigger${open ? " active" : ""}`}
        aria-expanded={open}
        onClick={() => setOpen((current) => !current)}
      >
        Filters
        {count === 0 ? null : <span className="filters-count">{count}</span>}
      </button>
      {open ? (
        <div className="filters-panel" role="dialog" aria-label="Task filters">
          <div className="filters-panel-head">
            <span>{count === 0 ? "No filters selected" : `${count} selected`}</span>
            <button
              type="button"
              disabled={count === 0}
              onClick={() => onChange(clearedFilters(query))}
            >
              Clear all
            </button>
            <button type="button" onClick={() => setOpen(false)}>
              Close
            </button>
          </div>

          <fieldset className="filter-group">
            <legend>Clues</legend>
            <CheckList
              values={clueTypes}
              selected={query.clueTypes}
              onToggle={(value) => set({ clueTypes: toggleValue(query.clueTypes, value) })}
            />
            <Segmented<ClueMatch>
              label="match"
              value={query.clueMatch}
              options={[
                { value: "any", label: "any clue" },
                { value: "all", label: "all clues" },
                { value: "exact", label: "exact set" },
              ]}
              onChange={(clueMatch) => set({ clueMatch })}
            />
            <RangeFields
              label="clue count"
              min={query.clueCountMin}
              max={query.clueCountMax}
              onMin={(clueCountMin) => set({ clueCountMin })}
              onMax={(clueCountMax) => set({ clueCountMax })}
            />
          </fieldset>

          <CheckGroup
            label="Clue operation"
            values={facets?.clue_operations ?? []}
            selected={query.clueOperations}
            onToggle={(clueOperation) =>
              set({
                clueOperations: toggleValue(query.clueOperations, clueOperation),
              })
            }
          />

          <CheckGroup
            label="Reasoning steps"
            values={steps}
            selected={query.steps}
            onToggle={(step) => set({ steps: toggleValue(query.steps, step) })}
          />

          <CheckGroup
            label="Answer meaning"
            values={facets?.answer_meanings ?? []}
            selected={query.answerMeanings}
            onToggle={(answerMeaning) =>
              set({
                answerMeanings: toggleValue(query.answerMeanings, answerMeaning),
              })
            }
          />

          <CheckGroup
            label="Answer format"
            values={facets?.answer_formats ?? []}
            selected={query.answerFormats}
            onToggle={(answerFormat) =>
              set({
                answerFormats: toggleValue(query.answerFormats, answerFormat),
              })
            }
          />

          <CheckGroup
            label="Target category"
            values={facets?.target_categories ?? []}
            selected={query.targetCategories}
            onToggle={(targetCategory) =>
              set({
                targetCategories: toggleValue(query.targetCategories, targetCategory),
              })
            }
          />

          <CheckGroup
            label="Review state"
            values={facets?.review_states ?? []}
            selected={query.reviewStates}
            onToggle={(reviewState) =>
              set({
                reviewStates: toggleValue(query.reviewStates, reviewState),
              })
            }
          />

          {(facets?.splits.length ?? 0) < 2 ? null : (
            <CheckGroup
              label="Split"
              values={facets?.splits ?? []}
              selected={query.splits}
              onToggle={(split) => set({ splits: toggleValue(query.splits, split) })}
            />
          )}

          {(facets?.subsets.length ?? 0) < 2 ? null : (
            <CheckGroup
              label="Subset"
              values={facets?.subsets ?? []}
              selected={query.subsets}
              onToggle={(subset) => set({ subsets: toggleValue(query.subsets, subset) })}
            />
          )}

          <SelectOne
            label="Program family"
            value={query.programFamilies[0] ?? ""}
            values={facets?.program_families ?? []}
            onChange={(programFamily) =>
              set({
                programFamilies: programFamily === "" ? [] : [programFamily],
              })
            }
          />

          <fieldset className="filter-group">
            <legend>Geometry</legend>
            <Segmented<Presence>
              label="required"
              value={query.geometryRequired}
              options={[
                { value: "", label: "any" },
                { value: "yes", label: "yes" },
                { value: "no", label: "no" },
              ]}
              onChange={(geometryRequired) => set({ geometryRequired })}
            />
          </fieldset>

          {runs.length === 0 ? null : (
            <fieldset className="filter-group">
              <legend>Eval run</legend>
              <div className="filter-checks">
                {runs.map((run) => (
                  <label key={run.run_id} className="filter-check" title={run.run_id}>
                    <input
                      type="checkbox"
                      checked={query.runs.includes(run.run_id)}
                      onChange={() => set({ runs: toggleValue(query.runs, run.run_id) })}
                    />
                    <span>
                      run {run.index} · {run.mode}
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          )}

          <CheckGroup
            label="Harness"
            values={harnesses}
            selected={query.harnesses}
            onToggle={(harness) => set({ harnesses: toggleValue(query.harnesses, harness) })}
          />

          {facets?.eval_traces_enabled ? (
            <fieldset className="filter-group">
              <legend>Eval traces</legend>
              <Segmented<Presence>
                label="present"
                value={query.evalTraces}
                options={[
                  { value: "", label: "any" },
                  { value: "yes", label: "has" },
                  { value: "no", label: "none" },
                ]}
                onChange={(evalTraces) => set({ evalTraces })}
              />
            </fieldset>
          ) : null}

          {gold ? (
            <fieldset className="filter-group">
              <legend>Gold record</legend>
              <RangeFields
                label="possible answers"
                min={query.possibleAnswerMin}
                max={query.possibleAnswerMax}
                onMin={(possibleAnswerMin) => set({ possibleAnswerMin })}
                onMax={(possibleAnswerMax) => set({ possibleAnswerMax })}
              />
              <CheckGroup
                label="State scope"
                values={facets?.state_scopes ?? []}
                selected={query.stateScopes}
                onToggle={(stateScope) =>
                  set({
                    stateScopes: toggleValue(query.stateScopes, stateScope),
                  })
                }
              />
            </fieldset>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
