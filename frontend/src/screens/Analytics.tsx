import { useEffect, useMemo, useState } from "react";
import {
  ArrowDownLeft,
  ArrowUpRight,
  Wallet,
  Lightbulb,
  PiggyBank,
  Target,
  TrendingUp,
  TrendingDown,
  CalendarDays,
  ChevronLeft,
  ChevronRight,
} from "lucide-react";
import { DatePicker, PageHeading, Panel, Stat, Donut } from "./ui";
import "./Pure.css";

type Period = "week" | "month" | "year" | "custom";
type Category = { name: string; amount: string; count: number };
type Point = { date: string; income: string; expense: string };
type BalancePoint = { date: string; balance: string };
type CategoryBudget = {
  id: number;
  category: string;
  monthlyLimit: string;
  spent: string;
  remaining: string;
};
const toCents = (value: string) => {
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole || "0") * 100n + BigInt((fraction + "00").slice(0, 2));
};
type AnalyticsData = {
  period: string;
  currency: string;
  from: string;
  to: string;
  income: string;
  expense: string;
  net: string;
  previousIncome: string;
  previousExpense: string;
  previousNet: string;
  averageExpense: string;
  largest: { title: string; amount: string; date: string }[];
  insights: string[];
  categories: Category[];
  trend: Point[];
  balanceTrend: BalancePoint[];
};
const formatAmount = (value: string, currency: string) => {
  const digits = currency === "JPY" ? 0 : 2;
  const scale = 10n ** BigInt(digits);
  const negative = value.startsWith("-");
  const [whole, fraction = ""] = value.replace("-", "").split(".");
  const minor =
    BigInt(whole || "0") * scale +
    BigInt((fraction + "0".repeat(digits)).slice(0, digits) || "0");
  const abs = minor < 0n ? -minor : minor;
  const symbols: Record<string, string> = {
    RUB: "₽",
    USD: "$",
    EUR: "€",
    JPY: "¥",
    CNY: "¥",
  };
  return (
    (negative || minor < 0n ? "−" : "") +
    new Intl.NumberFormat("ru-RU").format(abs / scale) +
    (digits > 0 ? "," + (abs % scale).toString().padStart(digits, "0") : "") +
    " " +
    (symbols[currency] || currency)
  );
};
const localDate = (date: Date) =>
  [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, "0"),
    String(date.getDate()).padStart(2, "0"),
  ].join("-");
const palette = [
  "#3478f6",
  "#78c9ee",
  "#8e7cf4",
  "#ffb56e",
  "#08a47f",
  "#ef8b8b",
];

export function AnalyticsExpenseChart({
  points,
  currency,
}: {
  points: Point[];
  currency: string;
}) {
  const [active, setActive] = useState<number | null>(null);
  const W = 720,
    H = 220,
    L = 48,
    R = 12,
    T = 14,
    B = 54,
    values = points.map((p) => Number(p.expense)),
    max = Math.max(1, ...values);
  const x = (i: number) =>
      L + i * (points.length > 1 ? (W - L - R) / (points.length - 1) : 0),
    y = (v: number) => T + (1 - v / max) * (H - T - B);
  const fmt = (v: number) =>
    new Intl.NumberFormat("ru-RU", {
      style: "currency",
      currency,
      maximumFractionDigits: 0,
    }).format(v);
  const total = values.reduce((a, b) => a + b, 0),
    selected = active === null ? null : points[active],
    amount = selected ? Number(selected.expense) : 0;
  const line = values.map((v, i) => x(i) + "," + y(v)).join(" ");
  return (
    <div className="analytics-expense-chart-layout">
      <div className="analytics-expense-chart">
        {selected && (
          <div className="analytics-expense-detail" role="status">
            <button
              type="button"
              className="analytics-expense-detail-close"
              aria-label={"Закрыть"}
              onClick={() => setActive(null)}
            >
              <span aria-hidden="true">×</span>
            </button>
            <span className="analytics-expense-detail-date">
              {new Date(selected.date + "T00:00:00").toLocaleDateString(
                "ru-RU",
                { weekday: "long", day: "numeric", month: "long" },
              )}
            </span>
            <strong>{fmt(amount)}</strong>
            <div>
              <span>Доходы</span>
              <b>{fmt(Number(selected.income))}</b>
            </div>
            <div>
              <span>Баланс дня</span>
              <b
                className={
                  Number(selected.income) - amount >= 0
                    ? "is-positive"
                    : "is-negative"
                }
              >
                {fmt(Number(selected.income) - amount)}
              </b>
            </div>
            <div>
              <span>Доля расходов периода</span>
              <b>
                {total
                  ? ((amount / total) * 100).toFixed(1).replace(".", ",")
                  : "0,0"}
                %
              </b>
            </div>
          </div>
        )}
        <svg
          viewBox={"0 0 " + W + " " + H}
          preserveAspectRatio="none"
          role="group"
          aria-label="Ежедневная динамика расходов"
        >
          <defs>
            <linearGradient
              id="analytics-expense-fill"
              x1="0"
              x2="0"
              y1="0"
              y2="1"
            >
              <stop offset="0%" stopColor="#35b6a2" stopOpacity=".28" />
              <stop offset="100%" stopColor="#35b6a2" stopOpacity=".015" />
            </linearGradient>
          </defs>
          {[0, 0.25, 0.5, 0.75, 1].map((f) => {
            const yy = T + f * (H - T - B);
            return (
              <g key={f}>
                <line
                  x1={L}
                  x2={W - R}
                  y1={yy}
                  y2={yy}
                  className="analytics-expense-gridline"
                />
                <text
                  x={L - 9}
                  y={yy + 3}
                  textAnchor="end"
                  className="analytics-expense-axis"
                >
                  {new Intl.NumberFormat("ru-RU", {
                    notation: "compact",
                    maximumFractionDigits: 1,
                  }).format(max * (1 - f))}
                </text>
              </g>
            );
          })}
          {points.length > 1 && (
            <polygon
              points={
                L +
                "," +
                (H - B) +
                " " +
                line +
                " " +
                x(points.length - 1) +
                "," +
                (H - B)
              }
              fill="url(#analytics-expense-fill)"
            />
          )}
          <polyline
            points={line}
            fill="none"
            stroke="#32b7a3"
            strokeWidth="3"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          {points.map((p, i) => (
            <g
              key={p.date}
              className="analytics-expense-point"
              role="button"
              tabIndex={0}
              aria-label={
                new Date(p.date + "T00:00:00").toLocaleDateString("ru-RU") +
                ": " +
                fmt(values[i])
              }
              onClick={() => setActive(i)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  setActive(i);
                }
              }}
            >
              <circle
                cx={x(i)}
                cy={y(values[i])}
                r={active === i ? 6 : 3.2}
                fill={active === i ? "#fff" : "#32b7a3"}
                stroke="#169b8b"
                strokeWidth={active === i ? 3 : 1.4}
              />
              <circle cx={x(i)} cy={y(values[i])} r="9" fill="transparent" />
              {points.length <= 35 && (
                <text
                  x={x(i)}
                  y={H - B + 17}
                  transform={"rotate(-48 " + x(i) + " " + (H - B + 17) + ")"}
                  textAnchor="end"
                  className="analytics-expense-date"
                >
                  {new Date(p.date + "T00:00:00").toLocaleDateString("ru-RU", {
                    day: "2-digit",
                    month: "2-digit",
                  })}
                </text>
              )}
            </g>
          ))}
        </svg>
        <div className="analytics-expense-hint">
          Нажмите на точку, чтобы посмотреть данные за день
        </div>
      </div>
      <aside className="analytics-expense-summary">
        <span className="analytics-expense-summary-title">
          <i /> Расходы
        </span>
        <div>
          <small>Всего за период</small>
          <strong>{fmt(total)}</strong>
        </div>
        <div>
          <small>В среднем за день</small>
          <strong>{fmt(values.length ? total / values.length : 0)}</strong>
        </div>
        <div>
          <small>Максимум за день</small>
          <strong>{fmt(Math.max(0, ...values))}</strong>
        </div>
        <div>
          <small>Дней с расходами</small>
          <strong>
            {values.filter((v) => v > 0).length} из {points.length}
          </strong>
        </div>
      </aside>
    </div>
  );
}

function BalanceTrendChart({
  values,
  labels,
  valueLabels,
  tickLabels,
  currency,
}: {
  values: number[];
  labels: string[];
  valueLabels: string[];
  tickLabels: string[];
  currency: string;
}) {
  const [active, setActive] = useState<number | null>(null);
  if (!values.length) return null;
  const first = values[0],
    current = values[values.length - 1],
    change = current - first;
  const changePercent = first !== 0 ? (change / Math.abs(first)) * 100 : null;
  const minValue = Math.min(...values),
    maxValue = Math.max(...values);
  const spread = Math.max(maxValue - minValue, Math.abs(maxValue) * 0.04, 1);
  const low = minValue - spread * 0.16,
    high = maxValue + spread * 0.16,
    range = Math.max(high - low, 1);
  const left = 58,
    right = 884,
    top = 18,
    bottom = 164;
  const coords = values.map((value, index) => ({
    x:
      values.length === 1
        ? 471
        : left + (index * (right - left)) / (values.length - 1),
    y: bottom - ((value - low) / range) * (bottom - top),
  }));
  const line = coords.map((point) => point.x + "," + point.y).join(" ");
  const axis = (value: number) =>
    new Intl.NumberFormat("ru-RU", {
      notation: "compact",
      maximumFractionDigits: 1,
    }).format(value);
  const changeText =
    (change > 0 ? "+" : "") +
    formatAmount(change.toFixed(currency === "JPY" ? 0 : 2), currency);
  const tone = change > 0 ? "positive" : change < 0 ? "negative" : "neutral";
  const indexes = tickLabels
    .map((label, index) => (label ? index : -1))
    .filter((index) => index >= 0);
  const activePoint = active === null ? null : coords[active];
  return (
    <div className="balance-trend">
      <div className="balance-trend-summary">
        <div className="balance-trend-current">
          <span>Текущий общий баланс</span>
          <strong>{valueLabels[valueLabels.length - 1]}</strong>
        </div>
        <div>
          <span>Изменение за период</span>
          <strong className={tone}>{changeText}</strong>
          {changePercent !== null && (
            <small className={tone}>
              {changePercent > 0 ? "+" : ""}
              {changePercent.toFixed(1).replace(".", ",")}%
            </small>
          )}
        </div>
        <div className="balance-trend-range">
          <span>Диапазон баланса</span>
          <strong>
            {axis(minValue)} – {axis(maxValue)}
          </strong>
        </div>
      </div>
      <div className="balance-trend-plot">
        {activePoint && active !== null && (
          <div
            className="balance-trend-tooltip"
            style={{
              left: activePoint.x / 9 + "%",
              top: Math.max(0, activePoint.y - 52) + "px",
            }}
          >
            <strong>{valueLabels[active]}</strong>
            <span>{labels[active]}</span>
          </div>
        )}
        <svg
          viewBox="0 0 900 190"
          preserveAspectRatio="none"
          role="group"
          aria-label="Динамика общего баланса счетов"
        >
          <defs>
            <linearGradient id="balance-area-fill" x1="0" x2="0" y1="0" y2="1">
              <stop offset="0%" stopColor="#4d91ff" stopOpacity=".24" />
              <stop offset="100%" stopColor="#4d91ff" stopOpacity=".015" />
            </linearGradient>
            <linearGradient
              id="balance-line-stroke"
              x1="0"
              x2="1"
              y1="0"
              y2="0"
            >
              <stop offset="0%" stopColor="#36b8b0" />
              <stop offset="100%" stopColor="#568fff" />
            </linearGradient>
          </defs>
          {[0, 1, 2, 3].map((index) => {
            const value = high - (index * range) / 3,
              y = top + (index * (bottom - top)) / 3;
            return (
              <g key={index}>
                <line
                  x1={left}
                  x2={right}
                  y1={y}
                  y2={y}
                  className="balance-trend-gridline"
                />
                <text x="0" y={y + 4} className="balance-trend-axis">
                  {axis(value)}
                </text>
              </g>
            );
          })}
          <polygon
            points={
              left + "," + bottom + " " + line + " " + right + "," + bottom
            }
            fill="url(#balance-area-fill)"
          />
          <polyline
            points={line}
            fill="none"
            stroke="url(#balance-line-stroke)"
            strokeWidth="3"
            strokeLinecap="round"
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
          />
          {coords.map((point, index) => {
            const stride = Math.max(1, Math.ceil(coords.length / 48));
            if (
              index !== 0 &&
              index !== coords.length - 1 &&
              index % stride !== 0 &&
              active !== index
            )
              return null;
            return (
              <g
                key={index}
                className="balance-trend-point"
                tabIndex={0}
                role="button"
                aria-label={labels[index] + ": " + valueLabels[index]}
                onMouseEnter={() => setActive(index)}
                onMouseLeave={() => setActive(null)}
                onFocus={() => setActive(index)}
                onBlur={() => setActive(null)}
              >
                <circle cx={point.x} cy={point.y} r="10" fill="transparent" />
                <circle
                  cx={point.x}
                  cy={point.y}
                  r={active === index ? 5.5 : 3.5}
                  className="balance-trend-dot"
                />
              </g>
            );
          })}
        </svg>
        <div className="balance-trend-dates">
          {indexes.map((index) => (
            <span key={index}>{tickLabels[index]}</span>
          ))}
        </div>
      </div>
      <div className="balance-trend-hint">
        <i /> Наведите на точку графика, чтобы посмотреть баланс на выбранную
        дату
      </div>
    </div>
  );
}

function Analytics() {
  const [period, setPeriod] = useState<Period>("month");
  const [currency, setCurrency] = useState<"RUB" | "USD" | "EUR" | "CNY">(
    "RUB",
  );
  const [from, setFrom] = useState(
    localDate(new Date(new Date().getFullYear(), new Date().getMonth(), 1)),
  );
  const [to, setTo] = useState(localDate(new Date()));
  const [data, setData] = useState<AnalyticsData | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [budgets, setBudgets] = useState<CategoryBudget[]>([]);
  const [budgetCategory, setBudgetCategory] = useState("");
  const [budgetAmount, setBudgetAmount] = useState("");
  const [budgetError, setBudgetError] = useState("");
  const [budgetBusy, setBudgetBusy] = useState(false);
  const [categoryPage, setCategoryPage] = useState(0);
  const [categoriesExpanded, setCategoriesExpanded] = useState(false);
  useEffect(() => {
    setCategoriesExpanded(false);
  }, [period, from, to, currency]);

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      setLoading(true);
      setError("");
      try {
        const params = new URLSearchParams({ period, currency });
        if (period === "custom") {
          params.set("from", from);
          params.set("to", to);
        }
        const response = await fetch(`/api/analytics?${params.toString()}`);
        const result = await response.json();
        if (!response.ok)
          throw new Error(result.error || "Не удалось загрузить аналитику");
        if (!cancelled) setData(result);
      } catch (e) {
        if (!cancelled)
          setError(
            e instanceof Error ? e.message : "Ошибка загрузки аналитики",
          );
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    void load();
    return () => {
      cancelled = true;
    };
  }, [period, from, to, currency]);

  const loadBudgets = async () => {
    try {
      const r = await fetch("/api/budgets");
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось загрузить бюджеты");
      setBudgets(d);
    } catch (e) {
      setBudgetError(e instanceof Error ? e.message : "Ошибка бюджетов");
    }
  };
  useEffect(() => {
    void loadBudgets();
  }, []);
  const saveBudget = async () => {
    setBudgetBusy(true);
    setBudgetError("");
    try {
      const r = await fetch("/api/budgets", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          category: budgetCategory,
          amount: budgetAmount.replace(",", "."),
        }),
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось сохранить бюджет");
      setBudgetCategory("");
      setBudgetAmount("");
      await loadBudgets();
    } catch (e) {
      setBudgetError(
        e instanceof Error ? e.message : "Ошибка сохранения бюджета",
      );
    } finally {
      setBudgetBusy(false);
    }
  };
  const removeBudget = async (id: number) => {
    try {
      const r = await fetch(`/api/budgets/${id}`, { method: "DELETE" });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось удалить бюджет");
      setBudgets((old) => old.filter((x) => x.id !== id));
    } catch (e) {
      setBudgetError(
        e instanceof Error ? e.message : "Ошибка удаления бюджета",
      );
    }
  };
  const totalExpenses = useMemo(
    () =>
      data?.categories.reduce(
        (sum, item) =>
          sum +
          BigInt(item.amount.split(".")[0] || "0") * 100n +
          BigInt((item.amount.split(".")[1] || "").padEnd(2, "0").slice(0, 2)),
        0n,
      ) ?? 0n,
    [data],
  );
  const categoryShares = useMemo(() => {
    if (!data?.categories.length || totalExpenses === 0n) return [];
    return data.categories.map(
      (item) =>
        Number(
          ((BigInt(item.amount.split(".")[0] || "0") * 100n +
            BigInt(
              (item.amount.split(".")[1] || "").padEnd(2, "0").slice(0, 2),
            )) *
            10000n) /
            totalExpenses,
        ) / 100,
    );
  }, [data, totalExpenses]);
  const categoryPageSize = 5;
  const categoryPageCount = Math.max(
    1,
    Math.ceil((data?.categories.length ?? 0) / categoryPageSize),
  );
  const visibleCategories =
    data?.categories.slice(
      categoryPage * categoryPageSize,
      (categoryPage + 1) * categoryPageSize,
    ) ?? [];
  useEffect(() => {
    setCategoryPage(0);
  }, [period, currency, from, to]);
  useEffect(() => {
    if (categoryPage >= categoryPageCount)
      setCategoryPage(Math.max(0, categoryPageCount - 1));
  }, [categoryPage, categoryPageCount]);
  const balanceValues = useMemo(
    () => data?.balanceTrend.map((item) => Number(item.balance)) ?? [],
    [data],
  );
  const balanceValueLabels = useMemo(
    () =>
      data?.balanceTrend.map((item) => formatAmount(item.balance, currency)) ??
      [],
    [data, currency],
  );
  const savingsRate =
    data && Number(data.income) > 0
      ? (Number(data.net) / Number(data.income)) * 100
      : 0;
  const compareText = (current: string, previous: string) => {
    const a = Number(current),
      b = Number(previous);
    if (!b) return a ? "нет базы для сравнения" : "без изменений";
    return (
      (a >= b ? "+" : "−") +
      Math.abs(((a - b) / b) * 100)
        .toFixed(1)
        .replace(".", ",") +
      "% к прошлому периоду"
    );
  };
  const balanceLabels = useMemo(
    () =>
      data?.balanceTrend.map((item) => {
        const date = new Date(item.date + "T00:00:00");
        return period === "year"
          ? date.toLocaleDateString("ru-RU", { month: "short" })
          : date.toLocaleDateString("ru-RU", {
              day: "2-digit",
              month: "2-digit",
            });
      }) ?? [],
    [data, period],
  );

  const balanceTickLabels = useMemo(
    () =>
      balanceLabels.map((label, index) =>
        balanceLabels.length <= 10 ||
        index === 0 ||
        index === balanceLabels.length - 1 ||
        index % 5 === 0
          ? label
          : "",
      ),
    [balanceLabels],
  );

  return (
    <div className="pure-page analytics-page">
      <div className="analytics-heading">
        <div>
          <div className="analytics-eyebrow">
            <span /> ФИНАНСОВАЯ КАРТИНА
          </div>
          <PageHeading
            title="Аналитика"
            subtitle={`Контролируйте денежный поток, расходы и динамику капитала в ${currency}. Валюты анализируются отдельно.`}
          />
        </div>
        <div className="analytics-heading-mark">
          <TrendingUp size={23} />
          <span>
            Ваши финансы
            <br />
            под контролем
          </span>
        </div>
      </div>
      <div className="analytics-toolbar">
        <div className="analytics-filter-group">
          <span className="analytics-filter-label">ВАЛЮТА</span>
          <div className="filter-pills analytics-currency-pills">
            {(["RUB", "USD", "EUR", "CNY"] as const).map((code) => (
              <button
                key={code}
                className={`filter-pill ${currency === code ? "active" : ""}`}
                onClick={() => setCurrency(code)}
              >
                {code}
              </button>
            ))}
          </div>
        </div>
        <div className="analytics-filter-group">
          <span className="analytics-filter-label">ПЕРИОД</span>
          <div className="filter-pills analytics-period-pills">
            {(
              [
                ["week", "Неделя"],
                ["month", "Месяц"],
                ["year", "Год"],
                ["custom", "Период"],
              ] as [Period, string][]
            ).map(([key, label]) => (
              <button
                key={key}
                className={`filter-pill ${period === key ? "active" : ""}`}
                onClick={() => setPeriod(key)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
      </div>
      {period === "custom" && (
        <div
          className="form-row analytics-custom-range"
          style={{ marginBottom: 16 }}
        >
          <DatePicker label="С даты" value={from} max={to} onChange={setFrom} />
          <DatePicker label="По дату" value={to} min={from} onChange={setTo} />
        </div>
      )}
      {loading && <div className="empty-note">Загружаем аналитику…</div>}
      {error && (
        <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
          {error}
        </p>
      )}
      {data && data.currency === currency && (
        <>
          <div className="analytics-period-caption">
            <CalendarDays size={14} /> {data.from} — {data.to} <span>·</span>{" "}
            сравнение с предыдущим равным периодом
          </div>
          <div className="analytics-overview-banner">
            <div className="analytics-overview-copy">
              <span>ИТОГ ЗА ПЕРИОД</span>
              <strong
                className={Number(data.net) >= 0 ? "positive" : "negative"}
              >
                {formatAmount(data.net, currency)}
              </strong>
              <small>
                {Number(data.net) >= 0
                  ? "Доходы превышают расходы"
                  : "Расходы превышают доходы"}
              </small>
            </div>
            <div className="analytics-overview-divider" />
            <div className="analytics-overview-metric">
              <span>Доля сбережений</span>
              <strong className={savingsRate >= 0 ? "positive" : "negative"}>
                {savingsRate.toFixed(1).replace(".", ",")}%
              </strong>
              <small>
                {savingsRate >= 20
                  ? "Уверенный темп накоплений"
                  : savingsRate > 0
                    ? "Есть пространство для роста"
                    : "Стоит пересмотреть расходы"}
              </small>
            </div>
            <div className="analytics-overview-icon">
              <Wallet size={24} />
            </div>
          </div>
          <div
            className="pure-grid four analytics-kpi-grid"
            style={{ marginTop: 14 }}
          >
            <Stat
              label="Доходы"
              value={formatAmount(data.income, currency)}
              change={compareText(data.income, data.previousIncome)}
              tone="mint"
              icon={<ArrowDownLeft size={17} />}
            />
            <Stat
              label="Расходы"
              value={formatAmount(data.expense, currency)}
              change={compareText(data.expense, data.previousExpense)}
              tone="violet"
              icon={<ArrowUpRight size={17} />}
            />
            <Stat
              label="Разница"
              value={formatAmount(data.net, currency)}
              change={
                "Прошлый период: " + formatAmount(data.previousNet, currency)
              }
              icon={<Wallet size={17} />}
            />
            <Stat
              label="Средний расход"
              value={formatAmount(data.averageExpense, currency)}
              change="На одну расходную операцию"
              tone="orange"
              icon={<TrendingDown size={17} />}
            />
          </div>
          <div
            className="pure-grid two analytics-chart-grid"
            style={{ marginTop: 18 }}
          >
            <Panel
              title="Динамика расходов"
              subtitle="Как менялись ежедневные траты"
              className="analytics-chart-panel"
            >
              {data.trend.length ? (
                <AnalyticsExpenseChart
                  points={data.trend}
                  currency={currency}
                />
              ) : (
                <div className="empty-note">
                  За этот период операций пока нет.
                </div>
              )}
            </Panel>
            <Panel
              title="Структура расходов"
              subtitle="Распределение бюджета по категориям"
              className="analytics-chart-panel analytics-structure-panel"
            >
              {data.categories.length ? (
                <div className="expense-structure">
                  <div className="expense-structure-summary">
                    <div>
                      <span>Всего расходов</span>
                      <strong>{formatAmount(data.expense, currency)}</strong>
                    </div>
                    <span className="expense-structure-count">
                      {data.categories.length} категорий
                    </span>
                  </div>
                  <div className="expense-structure-content">
                    <div className="expense-structure-donut">
                      <Donut
                        segments={categoryShares}
                        center="100%"
                        caption="расходов"
                      />
                      <span className="expense-structure-donut-caption">
                        по категориям
                      </span>
                    </div>
                    <div className="expense-structure-list" aria-live="polite">
                      {visibleCategories.map((item, localIndex) => {
                        const index =
                          categoryPage * categoryPageSize + localIndex;
                        const share = categoryShares[index] ?? 0;
                        const color = palette[index % palette.length];
                        return (
                          <div
                            className="expense-structure-item"
                            key={item.name}
                          >
                            <span className="expense-structure-name">
                              <i style={{ background: color }} />
                              {item.name}
                            </span>
                            <strong className="expense-structure-amount">
                              {formatAmount(item.amount, currency)}
                            </strong>
                            <strong className="expense-structure-share">
                              {share.toFixed(1).replace(".", ",")}%
                            </strong>
                            <span className="expense-structure-operations">
                              {item.count} оп.
                            </span>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                  <div className="expense-structure-footer">
                    <span>
                      Категории {categoryPage * categoryPageSize + 1}–
                      {Math.min(
                        (categoryPage + 1) * categoryPageSize,
                        data.categories.length,
                      )}{" "}
                      из {data.categories.length}
                    </span>
                    <div className="expense-structure-pagination">
                      <button
                        type="button"
                        aria-label="Предыдущие категории"
                        disabled={categoryPage === 0}
                        onClick={() =>
                          setCategoryPage((page) => Math.max(0, page - 1))
                        }
                      >
                        <ChevronLeft size={16} />
                      </button>
                      <strong>
                        {categoryPage + 1} / {categoryPageCount}
                      </strong>
                      <button
                        type="button"
                        aria-label="Следующие категории"
                        disabled={categoryPage + 1 >= categoryPageCount}
                        onClick={() =>
                          setCategoryPage((page) =>
                            Math.min(categoryPageCount - 1, page + 1),
                          )
                        }
                      >
                        <ChevronRight size={16} />
                      </button>
                    </div>
                  </div>
                </div>
              ) : (
                <div className="empty-note">
                  Нет расходов по категориям за выбранный период.
                </div>
              )}
            </Panel>
          </div>
          <div
            className="analytics-extra-grid analytics-detail-grid"
            style={{ marginTop: 18 }}
          >
            <Panel
              title="Финансовый пульс"
              subtitle="Ключевые показатели выбранного периода"
              className="analytics-detail-panel"
            >
              <div className="analytics-pulse-list">
                <div>
                  <span>
                    <PiggyBank size={16} /> Доля сбережений
                  </span>
                  <strong
                    className={savingsRate >= 0 ? "positive" : "negative"}
                  >
                    {savingsRate.toFixed(1).replace(".", ",")}%
                  </strong>
                  <small>
                    {savingsRate >= 20
                      ? "Хороший темп накоплений"
                      : savingsRate > 0
                        ? "Есть потенциал увеличить резерв"
                        : "Расходы съедают доходы"}
                  </small>
                </div>
                <div>
                  <span>
                    <TrendingUp size={16} /> Изменение расходов
                  </span>
                  <strong>
                    {compareText(data.expense, data.previousExpense)}
                  </strong>
                  <small>К предыдущему равному периоду</small>
                </div>
                <div>
                  <span>
                    <Target size={16} /> Расходных операций
                  </span>
                  <strong>
                    {data.categories.reduce((sum, item) => sum + item.count, 0)}
                  </strong>
                  <small>По всем категориям</small>
                </div>
                <div>
                  <span>
                    <Wallet size={16} /> Средний расход
                  </span>
                  <strong>{formatAmount(data.averageExpense, currency)}</strong>
                  <small>На одну расходную операцию</small>
                </div>
              </div>
            </Panel>
            <Panel
              title="Крупнейшие расходы"
              subtitle="Пять самых крупных операций периода"
              className="analytics-detail-panel"
            >
              {data.largest?.length ? (
                <div className="analytics-largest-list">
                  {data.largest.map((item, index) => (
                    <div key={index}>
                      <span className="analytics-rank">
                        {String(index + 1).padStart(2, "0")}
                      </span>
                      <div>
                        <strong>{item.title || "Расход"}</strong>
                        <small>{item.date}</small>
                      </div>
                      <b>{formatAmount(item.amount, currency)}</b>
                    </div>
                  ))}
                </div>
              ) : (
                <div className="empty-note">
                  Крупных расходов за период нет.
                </div>
              )}
            </Panel>
          </div>
          <div className="analytics-table-panel" style={{ marginTop: 16 }}>
            <Panel
              title="Подробная структура расходов"
              subtitle="Сумма, количество операций и доля каждой категории"
              className="analytics-table-panel-inner"
            >
              {data.categories.length ? (
                <>
                  <div className="analytics-table-wrap">
                    <table className="analytics-table">
                      <thead>
                        <tr>
                          <th>
                            {
                              "\u041a\u0430\u0442\u0435\u0433\u043e\u0440\u0438\u044f"
                            }
                          </th>
                          <th>
                            {"\u041e\u043f\u0435\u0440\u0430\u0446\u0438\u0439"}
                          </th>
                          <th>{"\u0421\u0443\u043c\u043c\u0430"}</th>
                          <th>{"\u0414\u043e\u043b\u044f"}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {data.categories
                          .slice(0, categoriesExpanded ? undefined : 10)
                          .map((item, index) => (
                            <tr key={item.name}>
                              <td>
                                <span className="analytics-table-category">
                                  <i
                                    style={{
                                      background:
                                        palette[index % palette.length],
                                    }}
                                  />
                                  {item.name}
                                </span>
                              </td>
                              <td>{item.count}</td>
                              <td className="amount-cell">
                                {formatAmount(item.amount, currency)}
                              </td>
                              <td>
                                <div className="analytics-share-cell">
                                  <span>
                                    {categoryShares[index]
                                      .toFixed(1)
                                      .replace(".", ",")}
                                    %
                                  </span>
                                  <i>
                                    <b
                                      style={{
                                        width: categoryShares[index] + "%",
                                        background:
                                          palette[index % palette.length],
                                      }}
                                    />
                                  </i>
                                </div>
                              </td>
                            </tr>
                          ))}
                      </tbody>
                      <tfoot>
                        <tr>
                          <td>{"\u0412\u0441\u0435\u0433\u043e"}</td>
                          <td>
                            {data.categories.reduce(
                              (sum, item) => sum + item.count,
                              0,
                            )}
                          </td>
                          <td>{formatAmount(data.expense, currency)}</td>
                          <td>100%</td>
                        </tr>
                      </tfoot>
                    </table>
                  </div>
                  {data.categories.length > 10 && (
                    <button
                      type="button"
                      className="analytics-table-expand"
                      aria-expanded={categoriesExpanded}
                      onClick={() => setCategoriesExpanded((value) => !value)}
                    >
                      <span>
                        {categoriesExpanded
                          ? "\u0421\u0432\u0435\u0440\u043d\u0443\u0442\u044c"
                          : `\u041f\u043e\u043a\u0430\u0437\u0430\u0442\u044c \u0432\u0441\u0435 \u043a\u0430\u0442\u0435\u0433\u043e\u0440\u0438\u0438 \u00b7 ${data.categories.length}`}
                      </span>
                      <ChevronRight size={16} />
                    </button>
                  )}
                </>
              ) : (
                <div className="empty-note">
                  {
                    "\u041d\u0435\u0442 \u0434\u0430\u043d\u043d\u044b\u0445 \u0434\u043b\u044f \u0442\u0430\u0431\u043b\u0438\u0446\u044b."
                  }
                </div>
              )}
            </Panel>
          </div>
          <div style={{ marginTop: 16 }}>
            <Panel
              title="Динамика общего баланса"
              subtitle="Изменение совокупного баланса личных счетов без внутренних переводов"
              className="analytics-balance-panel"
            >
              {balanceValues.length ? (
                <BalanceTrendChart
                  values={balanceValues}
                  labels={balanceLabels}
                  valueLabels={balanceValueLabels}
                  tickLabels={balanceTickLabels}
                  currency={currency}
                />
              ) : (
                <div className="empty-note">
                  Нет данных для динамики баланса.
                </div>
              )}
            </Panel>
          </div>
          {data.insights?.length > 0 && (
            <Panel
              title="Выводы по периоду"
              subtitle="Автоматические наблюдения по данным учёта"
              className="analytics-insights-panel"
            >
              <div className="analytics-observations">
                {data.insights.map((item, index) => (
                  <div key={index}>
                    <span>
                      <Lightbulb size={16} />
                    </span>
                    {item}
                  </div>
                ))}
                {data.categories[0] && (
                  <div>
                    <span>
                      <Target size={16} />
                    </span>
                    На категорию «{data.categories[0].name}» приходится{" "}
                    {categoryShares[0].toFixed(1).replace(".", ",")}% расходов.
                    Это первая точка для анализа бюджета.
                  </div>
                )}
              </div>
            </Panel>
          )}
        </>
      )}
      {currency === "RUB" && (
        <Panel
          title="Бюджеты категорий"
          subtitle="Месячные лимиты и контроль расходов"
          className="analytics-budget-panel"
        >
          <div className="pure-grid three" style={{ marginBottom: 14 }}>
            <label className="form-label">
              Категория
              <input
                className="pure-input"
                value={budgetCategory}
                onChange={(e) => setBudgetCategory(e.target.value)}
                maxLength={80}
                placeholder="Например, Продукты"
              />
            </label>
            <label className="form-label">
              Лимит на месяц, ₽
              <input
                className="pure-input"
                value={budgetAmount}
                onChange={(e) => setBudgetAmount(e.target.value)}
                placeholder="0.00"
              />
            </label>
            <div className="form-row" style={{ alignItems: "end" }}>
              <button
                className="pure-button"
                disabled={
                  budgetBusy ||
                  !budgetCategory.trim() ||
                  !/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(
                    budgetAmount,
                  ) ||
                  toCents(budgetAmount.replace(",", ".")) <= 0n
                }
                onClick={() => void saveBudget()}
              >
                {budgetBusy ? "Сохранение…" : "Сохранить лимит"}
              </button>
            </div>
          </div>
          {budgets.length === 0 ? (
            <div className="empty-note">
              Бюджеты не заданы. Добавьте лимит для категории, чтобы следить за
              расходами месяца.
            </div>
          ) : (
            <div className="transaction-list">
              {budgets.map((b) => {
                const spent = toCents(b.spent),
                  limit = toCents(b.monthlyLimit);
                const percent =
                  limit > 0n ? Number((spent * 10000n) / limit) / 100 : 0;
                const width = Math.max(0, Math.min(100, percent));
                return (
                  <div
                    className="transaction-row"
                    key={b.id}
                    style={{ gridTemplateColumns: "minmax(0,1fr) auto" }}
                  >
                    <span className="transaction-copy">
                      <strong>{b.category}</strong>
                      <small>
                        {formatAmount(b.spent, currency)} из{" "}
                        {formatAmount(b.monthlyLimit, currency)} ·{" "}
                        {percent.toFixed(1).replace(".", ",")}%
                      </small>
                      <span
                        className="progress-track"
                        style={{ display: "block", marginTop: 7 }}
                      >
                        <span
                          className="progress-fill"
                          style={{
                            width: width + "%",
                            background: percent > 100 ? "#ef6b78" : undefined,
                          }}
                        />
                      </span>
                      <small className={spent > limit ? "negative" : "muted"}>
                        {spent > limit
                          ? "Превышение: " +
                            formatAmount((spent - limit).toString(), currency)
                          : "Осталось: " + formatAmount(b.remaining, currency)}
                      </small>
                    </span>
                    <button
                      className="pure-button ghost"
                      aria-label="Удалить бюджет"
                      onClick={() => void removeBudget(b.id)}
                    >
                      Удалить
                    </button>
                  </div>
                );
              })}
            </div>
          )}
          {budgetError && (
            <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
              {budgetError}
            </p>
          )}
        </Panel>
      )}
    </div>
  );
}
export default Analytics;
