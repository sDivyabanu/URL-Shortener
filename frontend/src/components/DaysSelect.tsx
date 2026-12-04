const options = [7, 30, 90, 365]

/** Segmented control for the analytics window. */
export function DaysSelect({ value, onChange }: { value: number; onChange: (d: number) => void }) {
  return (
    <div role="radiogroup" aria-label="Time range" className="inline-flex rounded-lg border border-slate-200 bg-white p-0.5">
      {options.map((d) => (
        <button
          key={d}
          role="radio"
          aria-checked={value === d}
          onClick={() => onChange(d)}
          className={`rounded-md px-3 py-1.5 text-xs font-medium transition-colors ${value === d ? 'bg-slate-900 text-white' : 'text-slate-600 hover:text-slate-900'}`}
        >
          {d === 365 ? '1y' : `${d}d`}
        </button>
      ))}
    </div>
  )
}
