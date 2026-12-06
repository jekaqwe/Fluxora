import { useEffect, useMemo, useState } from "react";
import {
  ArrowDownLeft,
  ArrowUpRight,
  ArrowLeftRight,
  Coffee,
  ShoppingBag,
  Car,
  Wallet,
  Banknote,
} from "lucide-react";
import { PageHeading, Panel, Stat, Donut } from "./ui";
import { AnalyticsExpenseChart } from "./Analytics";
import "./Pure.css";
import QuickEntry from "./QuickEntry";

type Tx = {
  id: number;
  title: string;
  type: "income" | "expense" | "transfer" | "debt_payment" | "exchange" | "atm";
  amount: string;
  category: string;
  date: string;
  accountId: number;
  transferAccountId?: number;
  currency?: string;
  sourceAmount?: string;
  destinationAmount?: string;
  sourceCurrency?: string;
  destinationCurrency?: string;
  cashMovementType?: "withdrawal" | "deposit";
};
type Dashboard = {
  totalBalance: string;
  currencyBalances: Record<string, string>;
  cashBalance: string;
  cashBalances?: Record<string, string>;
  monthIncome: string;
  monthExpense: string;
  monthNet: string;
  monthIncomeByCurrency: Record<string, string>;
  monthExpenseByCurrency: Record<string, string>;
  monthNetByCurrency: Record<string, string>;
  recent: Tx[];
};
type Category = { name: string; amount: string; count: number };
type Point = { date: string; income: string; expense: string };
type Analytics = { categories: Category[]; trend: Point[] };
type Goal = {
  id: number;
  title: string;
  currentAmount: string;
  targetAmount: string;
  status: "active" | "paused" | "completed";
};
const money = (value: string) => {
  const negative = value.startsWith("-");
  const [whole, fraction = ""] = value.replace("-", "").split(".");
  const cents =
    BigInt(whole || "0") * 100n + BigInt((fraction + "00").slice(0, 2));
  return (
    (negative ? "−" : "") +
    new Intl.NumberFormat("ru-RU").format(cents / 100n) +
    "," +
    (cents % 100n).toString().padStart(2, "0") +
    " ₽"
  );
};
const moneyInCurrency = (value: string, currency: string) => {
  const negative = value.startsWith("-");
  const [whole, fraction = ""] = value.replace("-", "").split(".");
  const precision = currency === "JPY" ? 0 : 2;
  const amount = BigInt(whole || "0");
  const formattedWhole = new Intl.NumberFormat("ru-RU").format(amount);
  const formattedFraction =
    precision === 0 ? "" : "," + (fraction + "00").slice(0, 2);
  return `${negative ? "−" : ""}${formattedWhole}${formattedFraction} ${currency}`;
};
const cashCurrencyOrder = ["RUB", "USD", "EUR", "CNY"] as const;
const moneyByCurrency = (values: Record<string, string> | undefined) => {
  const entries = Object.entries(values || {});
  return entries.length
    ? entries
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([currency, value]) => moneyInCurrency(value, currency))
        .join(" · ")
    : "0 RUB";
};
const colors = [
  "#3478f6",
  "#78c9ee",
  "#8e7cf4",
  "#ffb56e",
  "#08a47f",
  "#ef8b8b",
];
const toCents = (value: string) => {
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole || "0") * 100n + BigInt((fraction + "00").slice(0, 2));
};

function Home() {
  const [dashboard, setDashboard] = useState<Dashboard | null>(null);
  const [analytics, setAnalytics] = useState<Analytics | null>(null);
  const [activeGoals, setActiveGoals] = useState<Goal[]>([]);
  const [error, setError] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);
  useEffect(() => {
    let cancelled = false;
    Promise.all([
      fetch("/api/dashboard"),
      fetch("/api/analytics?period=month&currency=RUB"),
      fetch("/api/goals"),
      fetch("/api/cash-wallet"),
      fetch("/api/cash-wallet/currency"),
    ])
      .then(async ([a, b, c, d, e]) => {
        const [summary, stats, goals, cash, foreignCash] = await Promise.all([
          a.json(),
          b.json(),
          c.json(),
          d.json(),
          e.json(),
        ]);
        if (!a.ok || !b.ok || !c.ok || !d.ok || !e.ok)
          throw new Error(
            summary.error ||
              stats.error ||
              goals.error ||
              cash.error ||
              "Не удалось загрузить главную страницу",
          );
        if (!cancelled) {
          const cashMovements = [
            ...(cash.movements || []),
            ...(foreignCash.movements || []),
          ];
          const atmOperations: Tx[] = cashMovements.map(
            (
              movement: {
                title: string;
                type: "withdrawal" | "deposit";
                amount: string;
                currency?: string;
                date: string;
                accountId?: number;
              },
              index: number,
            ) => ({
              id: -(index + 1),
              title: movement.title,
              type: "atm",
              cashMovementType: movement.type,
              amount: movement.amount,
              currency: movement.currency || "RUB",
              category: "ATM",
              date: movement.date,
              accountId: movement.accountId || 0,
            }),
          );
          const recent = [...(summary.recent || []), ...atmOperations]
            .sort(
              (left, right) =>
                right.date.localeCompare(left.date) || right.id - left.id,
            )
            .slice(0, 5);
          setDashboard({
            ...summary,
            recent,
            cashBalance: cash.balance || "0",
            cashBalances: {
              RUB: cash.balance || "0",
              ...(foreignCash.balances || {}),
            },
          });
          setAnalytics(stats);
          setActiveGoals(
            (goals as Goal[])
              .filter((goal) => goal.status === "active")
              .slice(0, 3),
          );
        }
      })
      .catch((e) => {
        if (!cancelled)
          setError(e instanceof Error ? e.message : "Ошибка загрузки");
      });
    return () => {
      cancelled = true;
    };
  }, [refreshKey]);
  const categoryTotal = useMemo(
    () =>
      analytics?.categories.reduce(
        (sum, item) =>
          sum +
          BigInt(item.amount.split(".")[0] || "0") * 100n +
          BigInt((item.amount.split(".")[1] || "").padEnd(2, "0").slice(0, 2)),
        0n,
      ) ?? 0n,
    [analytics],
  );
  const shares = useMemo(
    () =>
      analytics?.categories.map((item) => {
        const amount =
          BigInt(item.amount.split(".")[0] || "0") * 100n +
          BigInt((item.amount.split(".")[1] || "").padEnd(2, "0").slice(0, 2));
        return categoryTotal === 0n
          ? 0
          : Number((amount * 10000n) / categoryTotal) / 100;
      }) ?? [],
    [analytics, categoryTotal],
  );
  const trend = analytics?.trend ?? [];
  const foreignBalances = Object.fromEntries(
    Object.entries(dashboard?.currencyBalances || {}).filter(
      ([currency]) => currency !== "RUB",
    ),
  );
  const visibleCashCurrencies = cashCurrencyOrder.filter(
    (currency) =>
      currency === "RUB" ||
      Object.prototype.hasOwnProperty.call(
        dashboard?.cashBalances || {},
        currency,
      ),
  );
  return (
    <div className="pure-page" style={{ padding: 16 }}>
      <PageHeading title="Главная" subtitle="Всё важное. В одном потоке." />
      {error && (
        <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
          {error}
        </p>
      )}
      {!dashboard ? (
        <div className="empty-note">Загружаем финансовую сводку…</div>
      ) : (
        <>
          <QuickEntry onSaved={() => setRefreshKey((value) => value + 1)} />
          <div className="pure-grid four" style={{ marginTop: 16 }}>
            <Stat
              label="Банковские счета"
              value={moneyInCurrency(
                dashboard.currencyBalances.RUB || "0",
                "RUB",
              )}
              icon={<Wallet size={17} />}
            />
            <div
              className="stat-card compact-summary-card"
              aria-label="Наличные"
            >
              <div className="stat-top">
                <span>Наличные</span>
                <span className="stat-icon tone-mint">
                  <Banknote size={17} />
                </span>
              </div>
              <div className="compact-summary-lines cash-summary-lines">
                {Array.from(
                  { length: Math.ceil(visibleCashCurrencies.length / 2) },
                  (_, rowIndex) =>
                    visibleCashCurrencies.slice(rowIndex * 2, rowIndex * 2 + 2),
                ).map((row, rowIndex) => (
                  <div className="cash-summary-row" key={rowIndex}>
                    {row.map((currency, index) => (
                      <div className="cash-summary-pair" key={currency}>
                        {index > 0 && (
                          <span className="cash-summary-dot">•</span>
                        )}
                        <div className="cash-summary-item">
                          <span>{currency}</span>
                          <strong>
                            {moneyInCurrency(
                              (dashboard.cashBalances || {})[currency] ||
                                (currency === "RUB"
                                  ? dashboard.cashBalance
                                  : "0") ||
                                "0",
                              currency,
                            )}
                          </strong>
                        </div>
                      </div>
                    ))}
                  </div>
                ))}
              </div>
            </div>
            <div
              className="stat-card compact-summary-card"
              aria-label="Иностранные счета"
            >
              <div className="stat-top">
                <span>Иностранные счета</span>
                <span className="stat-icon tone-violet">
                  <ArrowLeftRight size={17} />
                </span>
              </div>
              <div className="compact-summary-lines">
                {Object.entries(foreignBalances)
                  .sort(([a], [b]) => a.localeCompare(b))
                  .map(([currency, value]) => (
                    <div className="compact-summary-line" key={currency}>
                      <span>{currency}</span>
                      <strong>{moneyInCurrency(value, currency)}</strong>
                    </div>
                  ))}
                {Object.keys(foreignBalances).length === 0 && (
                  <small className="muted">Нет счетов</small>
                )}
              </div>
            </div>
            <div className="stat-card" aria-label="Результат за месяц">
              <div className="stat-top">
                <span>Результат за месяц</span>
                <span className="stat-icon tone-blue">
                  <ArrowUpRight size={17} />
                </span>
              </div>
              <strong>{moneyByCurrency(dashboard.monthNetByCurrency)}</strong>
              <div
                style={{ display: "grid", gap: 5, marginTop: 8, fontSize: 11 }}
              >
                <span style={{ color: "#08a47f" }}>
                  Доходы: {moneyByCurrency(dashboard.monthIncomeByCurrency)}
                </span>
                <span style={{ color: "#f87171" }}>
                  Расходы: {moneyByCurrency(dashboard.monthExpenseByCurrency)}
                </span>
              </div>
            </div>
          </div>
          {activeGoals.length > 0 && (
            <div style={{ marginTop: 16 }}>
              <Panel
                title="Активная цель"
                subtitle="Ваши текущие планы накоплений"
              >
                <div className="pure-grid three">
                  {activeGoals.map((goal) => {
                    const current = toCents(goal.currentAmount);
                    const target = toCents(goal.targetAmount);
                    const progress =
                      target > 0n
                        ? Math.max(
                            0,
                            Math.min(
                              100,
                              Number((current * 10000n) / target) / 100,
                            ),
                          )
                        : 0;
                    return (
                      <div
                        key={goal.id}
                        style={{
                          minWidth: 0,
                          padding: 12,
                          borderRadius: 12,
                          background:
                            "var(--surface-soft, rgba(148,163,184,.08))",
                        }}
                      >
                        <strong
                          style={{
                            display: "block",
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                          }}
                        >
                          {goal.title}
                        </strong>
                        <div
                          className="legend-row"
                          style={{ marginTop: 10, gap: 6, flexWrap: "wrap" }}
                        >
                          <span>{money(goal.currentAmount)}</span>
                          <strong>{money(goal.targetAmount)}</strong>
                        </div>
                        <div
                          className="progress-track"
                          style={{
                            marginTop: 10,
                            height: 8,
                            overflow: "hidden",
                          }}
                        >
                          <div
                            className="progress-fill"
                            role="progressbar"
                            aria-label={`Прогресс цели ${goal.title}`}
                            aria-valuemin={0}
                            aria-valuemax={100}
                            aria-valuenow={Math.round(progress)}
                            style={{
                              width: progress + "%",
                              height: "100%",
                              transition: "width .25s ease",
                            }}
                          />
                        </div>
                        <small
                          className="muted"
                          style={{
                            display: "block",
                            marginTop: 6,
                            textAlign: "right",
                          }}
                        >
                          {progress.toFixed(1).replace(".", ",")}%
                        </small>
                      </div>
                    );
                  })}
                </div>
              </Panel>
            </div>
          )}
          <div className="pure-grid two" style={{ marginTop: 16 }}>
            <Panel title="Динамика расходов" subtitle="По дням текущего месяца">
              {trend.length ? (
                <AnalyticsExpenseChart points={trend} currency="RUB" />
              ) : (
                <div className="empty-note">
                  За этот месяц операций пока нет.
                </div>
              )}
            </Panel>
            <Panel
              title="Расходы по категориям"
              subtitle="Рублёвые расходы за текущий месяц"
            >
              {analytics?.categories.length ? (
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-around",
                    gap: 16,
                    flexWrap: "wrap",
                  }}
                >
                  <Donut
                    segments={shares}
                    center="100%"
                    caption="расходов"
                    labels={analytics.categories.map((item) => item.name)}
                    values={analytics.categories.map((item) =>
                      money(item.amount),
                    )}
                  />
                  <div className="chart-legend">
                    {analytics.categories.map((item, index) => (
                      <div className="category-legend-row" key={item.name}>
                        <i
                          className="legend-dot"
                          style={{ background: colors[index % colors.length] }}
                        />
                        <span className="category-legend-name">
                          {item.name}
                        </span>
                        <strong className="category-legend-value">
                          {money(item.amount)} ·{" "}
                          {shares[index].toFixed(1).replace(".", ",")}%
                        </strong>
                      </div>
                    ))}
                  </div>
                </div>
              ) : (
                <div className="empty-note">
                  Нет расходов по категориям за этот месяц.
                </div>
              )}
            </Panel>
          </div>
          <div className="pure-grid two" style={{ marginTop: 16 }}>
            <Panel title="Последние операции" subtitle="Пять последних записей">
              {dashboard.recent.length ? (
                <div className="transaction-list">
                  {dashboard.recent.map((item) => {
                    const Icon =
                      item.type === "atm"
                        ? Banknote
                        : item.type === "income"
                          ? ArrowDownLeft
                          : item.type === "transfer" ||
                              item.type === "debt_payment" ||
                              item.type === "exchange"
                            ? ArrowLeftRight
                            : item.category === "Транспорт"
                              ? Car
                              : item.category === "Кафе"
                                ? Coffee
                                : ShoppingBag;
                    const tone =
                      item.type === "income" ||
                      (item.type === "atm" &&
                        item.cashMovementType === "withdrawal")
                        ? "mint"
                        : item.type === "transfer" ||
                            item.type === "debt_payment" ||
                            item.type === "exchange"
                          ? "violet"
                          : "";
                    return (
                      <div className="transaction-row" key={item.id}>
                        <span className={`transaction-icon ${tone}`}>
                          <Icon size={16} />
                        </span>
                        <span className="transaction-copy">
                          <strong>{item.title}</strong>
                          <small>
                            {item.category} · {item.date}
                          </small>
                        </span>
                        <strong
                          className={`transaction-amount ${item.type === "income" || (item.type === "atm" && item.cashMovementType === "withdrawal") ? "positive" : item.type === "expense" || item.type === "atm" ? "negative" : ""}`}
                        >
                          {item.type === "income" ||
                          (item.type === "atm" &&
                            item.cashMovementType === "withdrawal")
                            ? "+"
                            : item.type === "expense"
                              ? "−"
                              : "↔ "}
                          {item.type === "exchange"
                            ? `${item.sourceAmount} ${item.sourceCurrency} → ${item.destinationAmount} ${item.destinationCurrency}`
                            : moneyInCurrency(
                                item.amount,
                                item.currency || "RUB",
                              )}
                        </strong>
                      </div>
                    );
                  })}
                </div>
              ) : (
                <div className="empty-note">
                  Добавьте первую операцию, и она появится здесь.
                </div>
              )}
            </Panel>
            <Panel title="Финансовый итог" subtitle="Текущий месяц">
              <div className="legend-row">
                <span>Доходы</span>
                <strong className="positive">
                  {moneyByCurrency(dashboard.monthIncomeByCurrency)}
                </strong>
              </div>
              <div className="legend-row" style={{ marginTop: 12 }}>
                <span>Расходы</span>
                <strong className="negative">
                  {moneyByCurrency(dashboard.monthExpenseByCurrency)}
                </strong>
              </div>
              <div className="legend-row" style={{ marginTop: 12 }}>
                <span>Чистый результат</span>
                <strong>{moneyByCurrency(dashboard.monthNetByCurrency)}</strong>
              </div>
              <div className="empty-note" style={{ marginTop: 16 }}>
                Переводы между вашими счетами не увеличивают доходы и расходы.
              </div>
            </Panel>
          </div>
        </>
      )}
    </div>
  );
}
export default Home;
