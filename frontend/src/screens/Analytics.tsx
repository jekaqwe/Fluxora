import { useEffect, useMemo, useState } from "react";
import { ArrowDownLeft, ArrowUpRight, Wallet, Sparkles, X, Send, Bot, Lightbulb, PiggyBank, Target, TrendingUp, TrendingDown, MessageCircle, CalendarDays } from "lucide-react";
import { PageHeading, Panel, Stat, Donut, LineChart } from "./ui";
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
  const minor = BigInt(whole || "0") * scale +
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
    (digits > 0
      ? "," + (abs % scale).toString().padStart(digits, "0")
      : "") +
    " " + (symbols[currency] || currency)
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

function Analytics() {
  const [period, setPeriod] = useState<Period>("month");
  const [currency, setCurrency] = useState<"RUB" | "USD" | "EUR" | "CNY">("RUB");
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
  const [assistantOpen, setAssistantOpen] = useState(false);
  const [chatInput, setChatInput] = useState("");
  const [chatMessages, setChatMessages] = useState<{role:"assistant"|"user";text:string}[]>([{role:"assistant",text:"Привет! Я финансовый помощник Fluxora. Помогу разобраться в цифрах, найти точки роста и объяснить финансовые термины. Спроси о своих расходах или выбери быстрый вопрос."}]);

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
  const trendValues = useMemo(() => {
    const values = data?.trend.map((item) => Number(item.expense)) ?? [];
    const max = Math.max(1, ...values);
    return values.map((value) => Math.max(4, Math.round((value / max) * 100)));
  }, [data]);
  const trendLabels = useMemo(
    () =>
      data?.trend.map((item) => {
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
  const balanceValues = useMemo(() => {
    const values = data?.balanceTrend.map((item) => Number(item.balance)) ?? [];
    if (!values.length) return [];
    const min = Math.min(...values),
      max = Math.max(...values);
    return values.map((value) =>
      max === min
        ? 50
        : Math.max(4, Math.min(100, 4 + ((value - min) / (max - min)) * 92)),
    );
  }, [data]);
  const savingsRate = data && Number(data.income) > 0 ? Number(data.net) / Number(data.income) * 100 : 0;
  const compareText = (current: string, previous: string) => {
    const a = Number(current), b = Number(previous);
    if (!b) return a ? "нет базы для сравнения" : "без изменений";
    return (a >= b ? "+" : "−") + Math.abs((a-b)/b*100).toFixed(1).replace(".", ",") + "% к прошлому периоду";
  };
  const answerAssistant = (question: string) => {
    if (!data) return;
    const q = question.toLowerCase();
    const top = data.categories[0];
    let answer = "";
    if (/эконом|сэконом|сократ|сберечь/.test(q)) answer = top ? "Самая затратная категория: «" + top.name + "», " + formatAmount(top.amount, currency) + " (" + (categoryShares[0] || 0).toFixed(1).replace(".", ",") + "% расходов). Начни с проверки повторяющихся необязательных покупок и установи реалистичный лимит на следующий месяц." : "Пока недостаточно расходов для анализа категорий. Продолжай учитывать операции, и мы найдём закономерности.";
    else if (/накоп|подушк/.test(q)) answer = "Твой результат за период: " + formatAmount(data.net, currency) + ". Финансовую подушку удобно измерять в месяцах обязательных расходов. Начни с резерва на один месяц, затем постепенно увеличивай его до 3–6 месяцев базовых трат.";
    else if (/бюджет|лимит/.test(q)) answer = budgets.length ? "У тебя настроено бюджетов: " + budgets.length + ". Следи за прогрессом лимитов каждую неделю и пересматривай их, если реальные расходы систематически отличаются от плана." : "Начни с лимитов для двух-трёх самых крупных категорий. Не распределяй весь доход до копейки: оставь резерв на непредвиденные расходы.";
    else if (/грамот|инфляц|процент/.test(q)) answer = "Три основы устойчивых финансов: регулярно учитывать операции, сначала формировать резерв, затем планировать крупные покупки. Сложный процент работает, когда доход остаётся вложенным и сам начинает приносить доход.";
    else answer = "Доходы: " + formatAmount(data.income, currency) + ". Расходы: " + formatAmount(data.expense, currency) + ". Итог: " + formatAmount(data.net, currency) + ". " + (top ? "Главная категория расходов: " + top.name + "." : "") + " Можешь спросить, где сэкономить, как планировать бюджет или создать подушку.";
    setChatMessages(old => [...old, {role:"user",text:question}, {role:"assistant",text:answer}]);
    setChatInput("");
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

  return (
    <div className="pure-page" style={{ padding: 16 }}>
      <PageHeading
        title="Аналитика"
        subtitle={`Операции и балансы в ${currency}. Разные валюты не суммируются.`}
      />
      <div className="filter-pills" style={{ marginBottom: 10 }}>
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
      <div className="filter-pills" style={{ marginBottom: 16 }}>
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
      {period === "custom" && (
        <div className="form-row" style={{ marginBottom: 16 }}>
          <label className="form-label">
            С даты
            <input
              className="pure-input"
              type="date"
              value={from}
              max={to}
              onChange={(e) => setFrom(e.target.value)}
            />
          </label>
          <label className="form-label">
            По дату
            <input
              className="pure-input"
              type="date"
              value={to}
              min={from}
              onChange={(e) => setTo(e.target.value)}
            />
          </label>
        </div>
      )}
      {loading && <div className="empty-note">Загружаем аналитику…</div>}
      {error && (
        <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
          {error}
        </p>
      )}
      {currency === "RUB" && (
      <Panel
        title="Бюджеты категорий"
        subtitle="Лимиты и суммы в рублях"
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
                      {formatAmount(b.spent, currency)} из {formatAmount(b.monthlyLimit, currency)}{" "}
                      · {percent.toFixed(1).replace(".", ",")}%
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
      {data && data.currency === currency && (
        <>
          <div className="analytics-period-caption"><CalendarDays size={14}/> {data.from} — {data.to} <span>·</span> сравнение с предыдущим равным периодом</div>
          <div className="pure-grid four" style={{ marginTop: 16 }}>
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
              change={"Прошлый период: " + formatAmount(data.previousNet, currency)}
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
          <div className="pure-grid two" style={{ marginTop: 16 }}>
            <Panel
              title="Динамика расходов"
              subtitle={`Период: ${data.from} – ${data.to}`}
            >
              {data.trend.length ? (
                <LineChart values={trendValues} labels={trendLabels} />
              ) : (
                <div className="empty-note">
                  За этот период операций пока нет.
                </div>
              )}
            </Panel>
            <Panel
              title="Структура расходов"
              subtitle="Распределение по категориям"
            >
              {data.categories.length ? (
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-around",
                    gap: 14,
                    flexWrap: "wrap",
                  }}
                >
                  <Donut
                    segments={categoryShares}
                    center="100%"
                    caption="расходов"
                  />
                  <div className="chart-legend">
                    {data.categories.map((item, index) => (
                      <div className="legend-row" key={item.name}>
                        <i
                          className="legend-dot"
                          style={{
                            background: palette[index % palette.length],
                          }}
                        />
                        <span>{item.name}</span>
                        <strong>
                          {categoryShares[index].toFixed(1).replace(".", ",")}%
                        </strong>
                      </div>
                    ))}
                  </div>
                </div>
              ) : (
                <div className="empty-note">
                  Нет расходов по категориям за выбранный период.
                </div>
              )}
            </Panel>
          </div>
          <div className="analytics-extra-grid" style={{ marginTop: 16 }}>
            <Panel title="Финансовый пульс" subtitle="Ключевые показатели выбранного периода">
              <div className="analytics-pulse-list">
                <div><span><PiggyBank size={16}/> Доля сбережений</span><strong className={savingsRate >= 0 ? "positive" : "negative"}>{savingsRate.toFixed(1).replace(".", ",")}%</strong><small>{savingsRate >= 20 ? "Хороший темп накоплений" : savingsRate > 0 ? "Есть потенциал увеличить резерв" : "Расходы съедают доходы"}</small></div>
                <div><span><TrendingUp size={16}/> Изменение расходов</span><strong>{compareText(data.expense, data.previousExpense)}</strong><small>К предыдущему равному периоду</small></div>
                <div><span><Target size={16}/> Расходных операций</span><strong>{data.categories.reduce((sum, item) => sum + item.count, 0)}</strong><small>По всем категориям</small></div>
                <div><span><Wallet size={16}/> Средний расход</span><strong>{formatAmount(data.averageExpense, currency)}</strong><small>На одну расходную операцию</small></div>
              </div>
            </Panel>
            <Panel title="Крупнейшие расходы" subtitle="Пять самых крупных операций периода">
              {data.largest?.length ? <div className="analytics-largest-list">{data.largest.map((item, index) => <div key={index}><span className="analytics-rank">{String(index+1).padStart(2,"0")}</span><div><strong>{item.title || "Расход"}</strong><small>{item.date}</small></div><b>{formatAmount(item.amount,currency)}</b></div>)}</div> : <div className="empty-note">Крупных расходов за период нет.</div>}
            </Panel>
          </div>
          <div className="analytics-table-panel" style={{ marginTop: 16 }}>
            <Panel title="Подробная структура расходов" subtitle="Сумма, количество операций и доля каждой категории">
              {data.categories.length ? <div className="analytics-table-wrap"><table className="analytics-table"><thead><tr><th>Категория</th><th>Операций</th><th>Сумма</th><th>Доля</th></tr></thead><tbody>{data.categories.map((item,index)=><tr key={item.name}><td><span className="analytics-table-category"><i style={{background:palette[index%palette.length]}}/>{item.name}</span></td><td>{item.count}</td><td className="amount-cell">{formatAmount(item.amount,currency)}</td><td><div className="analytics-share-cell"><span>{categoryShares[index].toFixed(1).replace(".",",")}%</span><i><b style={{width:categoryShares[index]+"%",background:palette[index%palette.length]}}/></i></div></td></tr>)}</tbody><tfoot><tr><td>Всего</td><td>{data.categories.reduce((sum,item)=>sum+item.count,0)}</td><td>{formatAmount(data.expense,currency)}</td><td>100%</td></tr></tfoot></table></div> : <div className="empty-note">Нет данных для таблицы.</div>}
            </Panel>
          </div>
          <div style={{ marginTop: 16 }}>
            <Panel
              title="Динамика общего баланса"
              subtitle="Баланс личных счетов с учётом доходов и расходов, без внутренних переводов"
            >
              {balanceValues.length ? (
                <LineChart values={balanceValues} labels={balanceLabels} />
              ) : (
                <div className="empty-note">
                  Нет данных для динамики баланса.
                </div>
              )}
            </Panel>
          </div>
          {data.insights?.length > 0 && <Panel title="Выводы по периоду" subtitle="Автоматические наблюдения по данным учёта"><div className="analytics-observations">{data.insights.map((item,index)=><div key={index}><span><Lightbulb size={16}/></span>{item}</div>)}{data.categories[0] && <div><span><Target size={16}/></span>На категорию «{data.categories[0].name}» приходится {categoryShares[0].toFixed(1).replace(".",",")}% расходов. Это первая точка для анализа бюджета.</div>}</div></Panel>}
        </>
      )}
      <button className={"fluxora-ai-launcher" + (assistantOpen ? " is-open" : "")} onClick={() => setAssistantOpen(value => !value)} aria-label="Открыть финансового помощника"><span className="ai-orbit"><Sparkles size={20}/></span><span className="ai-launcher-copy"><strong>Fluxora AI</strong><small>Финансовый помощник</small></span>{assistantOpen ? <X size={17}/> : <MessageCircle size={18}/>}</button>
      {assistantOpen && <section className="fluxora-ai-window" aria-label="Диалог с финансовым помощником">
        <header className="fluxora-ai-header"><div className="ai-avatar"><Bot size={21}/><i/></div><div><strong>Fluxora AI</strong><small><span/> Помощник по личным финансам</small></div><button onClick={()=>setAssistantOpen(false)} aria-label="Закрыть"><X size={18}/></button></header>
        <div className="fluxora-ai-context"><Sparkles size={14}/> Подсказки по выбранному периоду и валюте</div>
        <div className="fluxora-ai-messages">{chatMessages.map((message,index)=><div key={index} className={"fluxora-ai-message "+message.role}><span>{message.role==="assistant"?<Bot size={14}/>:"Вы"}</span><p>{message.text}</p></div>)}</div>
        <div className="fluxora-ai-prompts"><span>Быстрые вопросы</span><div>{["Где можно сэкономить?","Как создать подушку?","Объясни финансовую грамотность"].map(q=><button key={q} onClick={()=>answerAssistant(q)}>{q}</button>)}</div></div>
        <form className="fluxora-ai-input" onSubmit={event=>{event.preventDefault();if(chatInput.trim())answerAssistant(chatInput.trim());}}><input value={chatInput} onChange={event=>setChatInput(event.target.value)} placeholder="Спроси о своих финансах…" aria-label="Сообщение помощнику"/><button type="submit" disabled={!chatInput.trim()} aria-label="Отправить"><Send size={17}/></button></form>
        <div className="fluxora-ai-disclaimer">Подсказки носят информационный характер и не являются индивидуальной инвестиционной рекомендацией.</div>
      </section>}
    </div>
  );
}
export default Analytics;
