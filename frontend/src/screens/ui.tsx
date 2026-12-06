import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  ArrowUpRight,
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  TrendingUp,
} from "lucide-react";

const toLocalISODate = (date: Date) =>
  [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, "0"),
    String(date.getDate()).padStart(2, "0"),
  ].join("-");

export function DatePicker({
  value,
  onChange,
  min,
  max,
  label,
  placeholder = "Выберите дату",
}: {
  value: string;
  onChange: (value: string) => void;
  min?: string;
  max?: string;
  label?: string;
  placeholder?: string;
}) {
  const [open, setOpen] = useState(false);
  const [today, setToday] = useState("");
  const [popoverPosition, setPopoverPosition] = useState<{
    top: number;
    left: number;
  } | null>(null);
  const [month, setMonth] = useState(() => {
    const initial = value ? new Date(value + "T00:00:00") : new Date();
    return new Date(initial.getFullYear(), initial.getMonth(), 1);
  });
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const days = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const offset =
    (new Date(month.getFullYear(), month.getMonth(), 1).getDay() + 6) % 7;

  useEffect(() => {
    if (!open) return;
    const closeOnOutside = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    const closeOnScroll = () => setOpen(false);
    document.addEventListener("pointerdown", closeOnOutside);
    document.addEventListener("keydown", closeOnEscape);
    window.addEventListener("scroll", closeOnScroll, true);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutside);
      document.removeEventListener("keydown", closeOnEscape);
      window.removeEventListener("scroll", closeOnScroll, true);
    };
  }, [open]);

  const toggle = () => {
    if (!open) {
      const rect = triggerRef.current?.getBoundingClientRect();
      if (rect) {
        const width = Math.min(300, window.innerWidth - 28);
        const height = Math.min(330, window.innerHeight - 28);
        const left = Math.max(
          14,
          Math.min(rect.left, window.innerWidth - width - 14),
        );
        const below = window.innerHeight - rect.bottom - 12;
        const top =
          below >= height
            ? rect.bottom + 8
            : Math.max(14, rect.top - height - 8);
        setPopoverPosition({ top, left });
      }
      setToday(toLocalISODate(new Date()));
      if (value) {
        const selected = new Date(value + "T00:00:00");
        if (!Number.isNaN(selected.getTime()))
          setMonth(new Date(selected.getFullYear(), selected.getMonth(), 1));
      }
    }
    setOpen((current) => !current);
  };

  return (
    <div className="analytics-date-picker" ref={rootRef}>
      {label && <span className="form-label">{label}</span>}
      <button
        ref={triggerRef}
        type="button"
        className="analytics-date-trigger"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={toggle}
      >
        <CalendarDays size={15} />
        <span>
          {value
            ? new Date(value + "T00:00:00").toLocaleDateString("ru-RU")
            : placeholder}
        </span>
        <ChevronRight size={14} />
      </button>
      {open && (
        <div
          className="analytics-calendar-popover is-fixed"
          style={
            popoverPosition
              ? {
                  position: "fixed",
                  top: popoverPosition.top,
                  left: popoverPosition.left,
                }
              : undefined
          }
          role="dialog"
          aria-label="Выбор даты"
        >
          <header className="analytics-calendar-header">
            <button
              type="button"
              aria-label="Предыдущий месяц"
              onClick={() =>
                setMonth(new Date(month.getFullYear(), month.getMonth() - 1, 1))
              }
            >
              <ChevronLeft size={17} />
            </button>
            <strong>
              {month.toLocaleDateString("ru-RU", {
                month: "long",
                year: "numeric",
              })}
            </strong>
            <button
              type="button"
              aria-label="Следующий месяц"
              onClick={() =>
                setMonth(new Date(month.getFullYear(), month.getMonth() + 1, 1))
              }
            >
              <ChevronRight size={17} />
            </button>
          </header>
          <div className="analytics-calendar-grid analytics-calendar-weekdays">
            {["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"].map((day) => (
              <span key={day}>{day}</span>
            ))}
          </div>
          <div className="analytics-calendar-grid">
            {Array.from({ length: offset }, (_, index) => (
              <span key={"empty-" + index} />
            ))}
            {Array.from({ length: days }, (_, index) => {
              const day = index + 1;
              const iso = toLocalISODate(
                new Date(month.getFullYear(), month.getMonth(), day),
              );
              const selected = iso === value;
              const isToday = iso === today;
              const disabled = (!!min && iso < min) || (!!max && iso > max);
              return (
                <button
                  type="button"
                  key={iso}
                  disabled={disabled}
                  aria-pressed={selected}
                  className={[
                    selected ? "is-selected" : "",
                    isToday ? "is-today" : "",
                  ]
                    .filter(Boolean)
                    .join(" ")}
                  onClick={() => {
                    onChange(iso);
                    setOpen(false);
                  }}
                >
                  {day}
                </button>
              );
            })}
          </div>
          <footer className="analytics-calendar-footer">
            <button type="button" onClick={() => setOpen(false)}>
              Закрыть
            </button>
          </footer>
        </div>
      )}
    </div>
  );
}

export function PageHeading({
  title,
  subtitle,
  action,
}: {
  title: string;
  subtitle?: string;
  action?: ReactNode;
}) {
  return (
    <div className="page-heading">
      <div>
        <h1>{title}</h1>
        {subtitle && <p>{subtitle}</p>}
      </div>
      {action && <div className="page-heading-action">{action}</div>}
    </div>
  );
}
export function Panel({
  title,
  subtitle,
  action,
  children,
  className = "",
}: {
  title?: string;
  subtitle?: string;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`pure-panel ${className}`}>
      {(title || subtitle || action) && (
        <div className="panel-heading">
          <div>
            {title && <h2>{title}</h2>}
            {subtitle && <p>{subtitle}</p>}
          </div>
          {action}
        </div>
      )}
      {children}
    </section>
  );
}
export function Stat({
  label,
  value,
  change,
  tone = "blue",
  icon,
}: {
  label: string;
  value: string;
  change?: string;
  tone?: string;
  icon?: ReactNode;
}) {
  return (
    <div className="stat-card">
      <div className="stat-top">
        <span>{label}</span>
        <span className={`stat-icon tone-${tone}`}>
          {icon || <TrendingUp size={17} />}
        </span>
      </div>
      <strong>{value}</strong>
      {change && (
        <small className="stat-change">
          <TrendingUp size={13} />
          {change}
        </small>
      )}
    </div>
  );
}
export function Progress({
  value,
  color = "blue",
}: {
  value: number;
  color?: string;
}) {
  return (
    <div
      className="progress-track"
      role="progressbar"
      aria-valuenow={value}
      aria-valuemin={0}
      aria-valuemax={100}
    >
      <span
        className={`progress-fill fill-${color}`}
        style={{ width: `${Math.max(0, Math.min(100, value))}%` }}
      />
    </div>
  );
}
export function Donut({
  segments,
  center,
  caption,
  labels = [],
  values = [],
}: {
  segments: number[];
  center: string;
  caption?: string;
  labels?: string[];
  values?: string[];
}) {
  const colors = [
    "#3478f6",
    "#78c9ee",
    "#8e7cf4",
    "#ffb56e",
    "#08a47f",
    "#ef8b8b",
  ];
  const [active, setActive] = useState<number | null>(null);
  let offset = 0;
  const circles = segments.map((value, i) => {
    const current = offset;
    offset += value;
    return (
      <circle
        key={i}
        cx="60"
        cy="60"
        r="46"
        fill="none"
        stroke={colors[i % colors.length]}
        strokeWidth={active === i ? 17 : 13}
        strokeDasharray={`${value * 2.89} 289`}
        strokeDashoffset={-current * 2.89}
        transform="rotate(-90 60 60)"
        strokeLinecap="round"
        className="donut-segment"
        tabIndex={0}
        role="button"
        aria-label={`${labels[i] || "Категория"}: ${values[i] || value + "%"}`}
        onMouseEnter={() => setActive(i)}
        onMouseLeave={() => setActive(null)}
        onFocus={() => setActive(i)}
        onBlur={() => setActive(null)}
      >
        <title>
          {labels[i] || "Категория"}: {values[i] || value.toFixed(1) + "%"}
        </title>
      </circle>
    );
  });
  return (
    <div className="donut-wrap">
      <svg
        viewBox="0 0 120 120"
        role="group"
        aria-label="Расходы по категориям"
      >
        {circles}
      </svg>
      <div className="donut-center">
        <strong>
          {active === null
            ? center
            : (segments[active] || 0).toFixed(1).replace(".", ",") + "%"}
        </strong>
        <small>
          {active === null ? caption || "" : labels[active] || "Категория"}
        </small>
        {active !== null && values[active] && (
          <small className="donut-value">{values[active]}</small>
        )}
      </div>
    </div>
  );
}
export function LineChart({
  values = [35, 48, 42, 66, 58, 78, 72],
  labels = ["Янв", "Фев", "Мар", "Апр", "Май", "Июн", "Июл"],
  valueLabels = [],
  tickLabels,
  metricLabel = "Расходы",
  currency = "RUB",
  showSummary = false,
}: {
  values?: number[];
  labels?: string[];
  valueLabels?: string[];
  tickLabels?: string[];
  metricLabel?: string;
  currency?: string;
  showSummary?: boolean;
}) {
  const [active, setActive] = useState<number | null>(null);
  const max = Math.max(0, ...values);
  const min = Math.min(0, ...values);
  const span = Math.max(1, max - min);
  const coords = values.map((v, i) => ({
    x: values.length === 1 ? 150 : 12 + i * (276 / (values.length - 1)),
    y: 105 - ((v - min) / span) * 82,
  }));
  const points = coords.map((p) => `${p.x},${p.y}`).join(" ");
  const total = values.reduce((sum, value) => sum + value, 0);
  const average = values.length ? total / values.length : 0;
  const peak = values.length ? Math.max(...values) : 0;
  const fmt = (value: number) =>
    new Intl.NumberFormat("ru-RU", {
      style: "currency",
      currency,
      maximumFractionDigits: 0,
    }).format(value);
  const axisFmt = (value: number) =>
    new Intl.NumberFormat("ru-RU", {
      notation: "compact",
      maximumFractionDigits: 1,
    }).format(value);
  return (
    <div
      className={`line-chart-layout ${showSummary ? "" : "line-chart-layout-wide"}`}
    >
      <div className="line-chart">
        {active !== null && (
          <div
            className="line-chart-tooltip"
            style={{
              left: `${Math.max(15, Math.min(285, coords[active].x)) / 3}%`,
              top: `${(coords[active].y / 130) * 190 + 8}px`,
              transform: "translate(-50%, calc(-100% - 9px))",
            }}
          >
            <strong>{valueLabels[active] || fmt(values[active])}</strong>
            <span>{labels[active]}</span>
          </div>
        )}
        <svg
          viewBox="0 0 300 130"
          preserveAspectRatio="none"
          role="group"
          aria-label={`Интерактивный график: ${metricLabel.toLowerCase()}`}
        >
          <defs>
            <linearGradient id="line-fill" x1="0" x2="0" y1="0" y2="1">
              <stop offset="0%" stopColor="#6da8ff" stopOpacity=".28" />
              <stop offset="100%" stopColor="#6da8ff" stopOpacity="0" />
            </linearGradient>
          </defs>
          {[23, 49, 75, 101].map((y, i) => (
            <g key={y}>
              <line
                x1="8"
                x2="292"
                y1={y}
                y2={y}
                stroke="var(--chart-grid,#e9eef7)"
                strokeDasharray="3 5"
              />
              <text x="7" y={y - 3} className="chart-axis-label">
                {axisFmt(max - (i / 3) * span)}
              </text>
            </g>
          ))}
          {values.length > 1 && (
            <polygon
              points={`12,112 ${points} 288,112`}
              fill="url(#line-fill)"
            />
          )}
          <polyline
            points={points}
            fill="none"
            stroke="#438bfa"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          {coords.map((p, i) => (
            <circle
              key={i}
              cx={p.x}
              cy={p.y}
              r={active === i ? 2.8 : 1.75}
              fill={active === i ? "#fff" : "#438bfa"}
              stroke="#3478f6"
              strokeWidth="1"
              className="line-chart-point"
              tabIndex={0}
              role="button"
              aria-label={`${labels[i]}: ${valueLabels[i] || fmt(values[i])}`}
              onMouseEnter={() => setActive(i)}
              onMouseLeave={() => setActive(null)}
              onFocus={() => setActive(i)}
              onBlur={() => setActive(null)}
            >
              <title>
                {labels[i]}: {valueLabels[i] || fmt(values[i])}
              </title>
            </circle>
          ))}
        </svg>
        <div className="chart-labels">
          {(tickLabels || labels).map((label, i) => (
            <span key={i}>{label}</span>
          ))}
        </div>
      </div>
      {showSummary && (
        <aside
          className="line-chart-legend"
          aria-label={`Сводка: ${metricLabel.toLowerCase()}`}
        >
          <span className="line-chart-legend-title">
            <i /> {metricLabel}
          </span>
          <div>
            <small>Всего за период</small>
            <strong>{fmt(total)}</strong>
          </div>
          <div>
            <small>В среднем за день</small>
            <strong>{fmt(average)}</strong>
          </div>
          <div>
            <small>Максимум за день</small>
            <strong>{fmt(peak)}</strong>
          </div>
        </aside>
      )}
    </div>
  );
}
export function BarChart({
  values = [42, 58, 47, 75, 64, 88, 70],
  labels = ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"],
}: {
  values?: number[];
  labels?: string[];
}) {
  return (
    <div className="bar-chart">
      {values.map((v, i) => (
        <div className="bar-column" key={i}>
          <div className="bar-track">
            <span
              style={{ height: `${v}%` }}
              className={i === 3 ? "bar-highlight" : ""}
            />
          </div>
          <small>{labels[i]}</small>
        </div>
      ))}
    </div>
  );
}
export function LinkAction({
  children,
  onClick,
}: {
  children: string;
  onClick?: () => void;
}) {
  return (
    <button className="text-action" type="button" onClick={onClick}>
      {children}
      <ArrowUpRight size={14} />
    </button>
  );
}
export const money = (value: number) =>
  new Intl.NumberFormat("ru-RU", {
    style: "currency",
    currency: "RUB",
    maximumFractionDigits: 0,
  }).format(value);

export function ConfirmPopover({
  title,
  message,
  warning,
  confirmLabel = "Удалить",
  actionsClassName = "",
  onConfirm,
  onCancel,
}: {
  title: string;
  message: string;
  warning?: string;
  confirmLabel?: string;
  actionsClassName?: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <div
      className="confirm-popover-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onCancel();
      }}
    >
      <div
        className="confirm-popover"
        role="dialog"
        aria-modal="true"
        aria-labelledby="confirm-popover-title"
      >
        <strong id="confirm-popover-title">{title}</strong>
        <p>{message}</p>
        {warning && <p className="confirm-popover-warning">{warning}</p>}
        <div className={`confirm-popover-actions ${actionsClassName}`}>
          <button
            type="button"
            className="pure-button ghost"
            onClick={onCancel}
          >
            Отмена
          </button>
          <button
            type="button"
            className="pure-button danger"
            onClick={onConfirm}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
