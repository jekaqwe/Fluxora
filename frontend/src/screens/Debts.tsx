import { DatePicker } from "./ui";
import { useEffect, useState } from "react";
import { ConfirmPopover, PageHeading, Panel, Stat } from "./ui";
import {
  Plus,
  ArrowDownLeft,
  ArrowUpRight,
  Trash2,
  History,
  X,
} from "lucide-react";
import "./Pure.css";

type Account = {
  id: number;
  name: string;
  structureType: string;
  currency: string;
  status: string;
};
type Product = { id: number; name: string; type: string };
type CreditProduct = {
  id: number;
  accountId: number;
  debtId: number;
  productType: string;
  bankName: string;
  principal: string;
  debt: string;
  monthlyPayment: string;
  overdueAmount: string;
  penaltyAmount: string;
  interestAmount: string;
  paidAmount: string;
};
type Debt = {
  id: number;
  name: string;
  direction: "i_owe" | "owed_to_me";
  initialAmount: string;
  remainingAmount: string;
  dueDate?: string;
  comment: string;
  status: "open" | "closed";
  createdAt: string;
};
type Payment = {
  id: number;
  amount: string;
  accountId: number;
  transactionId: number;
  date: string;
  comment: string;
  createdAt: string;
};
const toCents = (v: string) => {
  const [whole, fraction = ""] = v.replace(",", ".").split(".");
  return BigInt(whole || "0") * 100n + BigInt((fraction + "00").slice(0, 2));
};
const money = (v: string) => {
  const neg = v.startsWith("-");
  const abs = v.replace("-", "");
  const cents = toCents(abs);
  return (
    (neg ? "−" : "") +
    new Intl.NumberFormat("ru-RU").format(cents / 100n) +
    "," +
    (cents % 100n).toString().padStart(2, "0") +
    " ₽"
  );
};
const today = () => {
  const d = new Date();
  return [
    d.getFullYear(),
    String(d.getMonth() + 1).padStart(2, "0"),
    String(d.getDate()).padStart(2, "0"),
  ].join("-");
};

function Debts() {
  const [debts, setDebts] = useState<Debt[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [creditProducts, setCreditProducts] = useState<CreditProduct[]>([]);
  const [paymentMethod, setPaymentMethod] = useState<"account" | "cash_atm">(
    "account",
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [showForm, setShowForm] = useState(false);
  const [name, setName] = useState("");
  const [direction, setDirection] = useState<"i_owe" | "owed_to_me">("i_owe");
  const [initialAmount, setInitialAmount] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [comment, setComment] = useState("");
  const [paymentDebtId, setPaymentDebtId] = useState<number | null>(null);
  const [paymentAmount, setPaymentAmount] = useState("");
  const [paymentAccountId, setPaymentAccountId] = useState("");
  const [paymentProducts, setPaymentProducts] = useState<Product[]>([]);
  const [paymentProductId, setPaymentProductId] = useState("");
  const [paymentDate, setPaymentDate] = useState(today());
  const [paymentKey, setPaymentKey] = useState("");
  const [history, setHistory] = useState<Record<number, Payment[]>>({});
  const [historyDebtId, setHistoryDebtId] = useState<number | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<number | null>(null);

  const load = async () => {
    try {
      const [d, a, cp] = await Promise.all([
        fetch("/api/debts"),
        fetch("/api/accounts"),
        fetch("/api/credit-products"),
      ]);
      const [debtData, accountData, creditData] = await Promise.all([
        d.json(),
        a.json(),
        cp.json(),
      ]);
      if (!d.ok || !a.ok || !cp.ok)
        throw new Error(
          "Не удалось загрузить долги, счета и кредитные продукты",
        );
      setDebts(debtData);
      setCreditProducts(creditData);
      const eligibleAccounts = (accountData as Account[]).filter(
        (account) =>
          account.status === "active" &&
          account.currency === "RUB" &&
          (account.structureType === "ordinary" ||
            account.structureType === "savings"),
      );
      setAccounts(eligibleAccounts);
      if (eligibleAccounts.length && !paymentAccountId) {
        const firstAccount = eligibleAccounts[0];
        setPaymentAccountId(String(firstAccount.id));
        if (firstAccount.structureType === "ordinary") {
          const productsResponse = await fetch(
            "/api/products?accountId=" + firstAccount.id,
          );
          const products = (await productsResponse.json()) as Product[];
          const debitProducts = products.filter(
            (product) => product.type === "debit_card",
          );
          setPaymentProducts(debitProducts);
          setPaymentProductId(
            debitProducts[0] ? String(debitProducts[0].id) : "",
          );
        }
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка загрузки");
    } finally {
      setLoading(false);
    }
  };
  useEffect(() => {
    void load();
  }, []);
  const create = async () => {
    setError("");
    try {
      const r = await fetch("/api/debts", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name,
          direction,
          initialAmount: initialAmount.replace(",", "."),
          dueDate,
          comment,
        }),
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось создать долг");
      setDebts((old) => [d, ...old]);
      setShowForm(false);
      setName("");
      setInitialAmount("");
      setComment("");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка создания");
    }
  };
  const pay = async () => {
    if (paymentDebtId === null) return;
    setError("");
    try {
      const r = await fetch(`/api/debts/${paymentDebtId}/payments`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          amount: paymentAmount.replace(",", "."),
          accountId:
            paymentMethod === "cash_atm" ? 0 : Number(paymentAccountId),
          productId: Number(paymentProductId || 0),
          paymentMethod,
          date: paymentDate,
          comment: "",
          idempotencyKey: paymentKey,
        }),
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось записать платёж");
      setPaymentDebtId(null);
      setPaymentAmount("");
      setPaymentKey("");
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка платежа");
    }
  };
  const remove = async (id: number) => {
    try {
      const r = await fetch(`/api/debts/${id}`, { method: "DELETE" });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось удалить долг");
      setDebts((old) => old.filter((x) => x.id !== id));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка удаления");
    }
  };
  const toggleStatus = async (debt: Debt) => {
    try {
      const r = await fetch(`/api/debts/${debt.id}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: debt.name,
          dueDate: debt.dueDate || "",
          comment: debt.comment,
          status: debt.status === "open" ? "closed" : "open",
        }),
      });
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось изменить статус");
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка статуса");
    }
  };
  const showHistory = async (id: number) => {
    if (historyDebtId === id) {
      setHistoryDebtId(null);
      return;
    }
    try {
      const r = await fetch(`/api/debts/${id}/payments`);
      const d = await r.json();
      if (!r.ok) throw new Error(d.error || "Не удалось загрузить историю");
      setHistory((old) => ({ ...old, [id]: d }));
      setHistoryDebtId(id);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка истории");
    }
  };
  const iOwe = debts
    .filter((d) => d.direction === "i_owe" && d.status === "open")
    .reduce((s, d) => s + toCents(d.remainingAmount), 0n);
  const owed = debts
    .filter((d) => d.direction === "owed_to_me" && d.status === "open")
    .reduce((s, d) => s + toCents(d.remainingAmount), 0n);

  return (
    <div className="pure-page">
      <PageHeading
        title="Долги и кредиты"
        subtitle="Упрощённый учёт обязательств и возвратов"
        action={
          <button
            className="pure-button"
            onClick={() => setShowForm((v) => !v)}
          >
            <Plus size={15} />
            Добавить долг
          </button>
        }
      />
      <div className="pure-grid two">
        <Stat
          label="Я должен"
          value={moneyCents(iOwe)}
          tone="violet"
          icon={<ArrowUpRight size={17} />}
        />
        <Stat
          label="Мне должны"
          value={moneyCents(owed)}
          tone="mint"
          icon={<ArrowDownLeft size={17} />}
        />
      </div>
      {showForm && (
        <button
          type="button"
          className="debt-modal-backdrop"
          aria-label="Закрыть окно создания долгов"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setShowForm(false);
          }}
        >
          <section
            className="debt-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="debt-modal-title"
          >
            <div className="debt-modal-heading">
              <div>
                <strong id="debt-modal-title">Новый долг</strong>
                <small>Заполните информацию об обязательстве</small>
              </div>
              <button
                type="button"
                className="pure-button ghost debt-modal-close"
                aria-label="Закрыть"
                onClick={() => setShowForm(false)}
              >
                <X size={17} />
              </button>
            </div>
            <div className="pure-grid two">
              <label className="form-label">
                Название
                <input
                  className="pure-input"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="Например, долг Ване"
                />
              </label>
              <label className="form-label">
                Направление
                <select
                  className="pure-select"
                  value={direction}
                  onChange={(e) =>
                    setDirection(e.target.value as "i_owe" | "owed_to_me")
                  }
                >
                  <option value="i_owe">Я должен</option>
                  <option value="owed_to_me">Мне должны</option>
                </select>
              </label>
              <label className="form-label">
                Сумма, ₽
                <input
                  className="pure-input"
                  value={initialAmount}
                  onChange={(e) => setInitialAmount(e.target.value)}
                  placeholder="0.00"
                />
              </label>
              <label className="form-label">
                Срок возврата
                <DatePicker value={dueDate} onChange={setDueDate} />
              </label>
              <label className="form-label debt-modal-comment">
                Комментарий
                <input
                  className="pure-input"
                  value={comment}
                  onChange={(e) => setComment(e.target.value)}
                  maxLength={1000}
                />
              </label>
            </div>
            {error && (
              <p role="alert" className="debt-modal-error">
                {error}
              </p>
            )}
            <div className="debt-modal-actions">
              <button
                type="button"
                className="pure-button ghost"
                onClick={() => setShowForm(false)}
              >
                Отмена
              </button>
              <button
                type="button"
                className="pure-button"
                disabled={
                  !name.trim() ||
                  !/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(
                    initialAmount,
                  ) ||
                  toCents(initialAmount) <= 0n
                }
                onClick={() => void create()}
              >
                Сохранить долг
              </button>
            </div>
          </section>
        </button>
      )}
      {loading ? (
        <div className="empty-note">Загружаем долги…</div>
      ) : debts.length === 0 ? (
        <div className="empty-note">Долгов пока нет.</div>
      ) : (
        <div className="pure-grid two" style={{ marginTop: 16 }}>
          {debts.map((debt) => (
            <Panel
              key={debt.id}
              title={debt.name}
              subtitle={debt.direction === "i_owe" ? "Я Должен" : "Мне должны"}
            >
              <div className="legend-row">
                <span>Остаток</span>
                <strong>{money(debt.remainingAmount)}</strong>
              </div>
              <div className="legend-row" style={{ marginTop: 8 }}>
                <span>Изначальная сумма</span>
                <strong>{money(debt.initialAmount)}</strong>
              </div>
              {creditProducts
                .filter((credit) => credit.debtId === debt.id)
                .map((credit) => (
                  <div key={credit.id} className="credit-debt-details">
                    <strong>
                      {credit.bankName} ·{" "}
                      {(
                        {
                          cash_loan: "Кредит наличными",
                          credit_card: "Кредитная карта",
                          refinancing: "Рефинансирование",
                          mortgage: "Ипотека",
                          auto_loan: "Автокредит",
                          education_loan: "Образовательный кредит",
                          pos_installment: "POS-кредит / рассрочка",
                          secured_real_estate: "Кредит под залог недвижимости",
                          overdraft: "Овердрафт",
                          microloan: "Микрозайм",
                        } as Record<string, string>
                      )[credit.productType] || credit.productType}
                    </strong>
                    <small>
                      Ежемесячный платёж: {money(credit.monthlyPayment)}
                    </small>
                  </div>
                ))}
              <div className="legend-row" style={{ marginTop: 8 }}>
                <span>Срок</span>
                <strong>{debt.dueDate || "Не задан"}</strong>
              </div>
              <div className="legend-row" style={{ marginTop: 8 }}>
                <span>Статус</span>
                <strong>
                  {debt.status === "open" ? "Активен" : "В архиве"}
                </strong>
              </div>
              <div
                className="form-row"
                style={{ marginTop: 12, flexWrap: "wrap" }}
              >
                <button
                  className="pure-button"
                  disabled={
                    debt.status !== "open" ||
                    toCents(debt.remainingAmount) <= 0n ||
                    (accounts.length === 0 &&
                      !creditProducts.some(
                        (credit) =>
                          credit.debtId === debt.id &&
                          credit.productType === "cash_loan",
                      ))
                  }
                  onClick={() => {
                    setPaymentDebtId(debt.id);
                    setPaymentMethod("account");
                    setPaymentKey(crypto.randomUUID());
                    const selected = accounts.find(
                      (account) => account.id === Number(paymentAccountId),
                    );
                    if (selected?.structureType === "ordinary") {
                      void fetch("/api/products?accountId=" + selected.id)
                        .then((response) => response.json())
                        .then((items: Product[]) => {
                          const debitProducts = items.filter(
                            (product) => product.type === "debit_card",
                          );
                          setPaymentProducts(debitProducts);
                          setPaymentProductId(
                            debitProducts[0] ? String(debitProducts[0].id) : "",
                          );
                        });
                    } else {
                      setPaymentProducts([]);
                      setPaymentProductId("");
                    }
                  }}
                >
                  Платёж
                </button>
                <button
                  className="pure-button ghost"
                  onClick={() => void showHistory(debt.id)}
                >
                  <History size={14} />
                  История
                </button>
                <button
                  className="pure-button ghost"
                  onClick={() => void toggleStatus(debt)}
                >
                  {debt.status === "open" ? "В архив" : "Вернуть в активные"}
                </button>
                <button
                  className="pure-button ghost"
                  onClick={() => setConfirmDeleteId(debt.id)}
                >
                  <Trash2 size={14} />
                </button>
              </div>
              {paymentDebtId === debt.id && (
                <div
                  className="debt-modal-backdrop"
                  onMouseDown={(e) => {
                    if (e.target === e.currentTarget) setPaymentDebtId(null);
                  }}
                >
                  <section
                    className="debt-modal"
                    role="dialog"
                    aria-modal="true"
                    aria-label="Платёж по долгу"
                  >
                    <div className="debt-modal-heading">
                      <div>
                        <strong>Платёж по долгу</strong>
                        <small>
                          {debt.name} · Остаток {money(debt.remainingAmount)}
                        </small>
                      </div>
                      <button
                        type="button"
                        className="pure-button ghost debt-modal-close"
                        aria-label="Закрыть"
                        onClick={() => setPaymentDebtId(null)}
                      >
                        <X size={17} />
                      </button>
                    </div>
                    <div style={{ marginTop: 12 }}>
                      {creditProducts.some(
                        (credit) =>
                          credit.debtId === debt.id &&
                          credit.productType === "cash_loan",
                      ) && (
                        <label className="form-label">
                          Способ погашения
                          <select
                            className="pure-select"
                            value={paymentMethod}
                            onChange={(e) =>
                              setPaymentMethod(
                                e.target.value as "account" | "cash_atm",
                              )
                            }
                          >
                            <option value="account">С банковского счёта</option>
                            <option value="cash_atm">
                              ATM · Пополнение наличными
                            </option>
                          </select>
                        </label>
                      )}
                      <label className="form-label">
                        Сумма платежа
                        <input
                          className="pure-input"
                          value={paymentAmount}
                          onChange={(e) => setPaymentAmount(e.target.value)}
                        />
                      </label>
                      {paymentMethod !== "cash_atm" && (
                        <>
                          <label
                            className="form-label"
                            style={{ marginTop: 8 }}
                          >
                            Счёт
                            <select
                              className="pure-select"
                              value={paymentAccountId}
                              onChange={async (e) => {
                                const nextId = e.target.value;
                                setPaymentAccountId(nextId);
                                const selected = accounts.find(
                                  (account) => account.id === Number(nextId),
                                );
                                setPaymentProducts([]);
                                setPaymentProductId("");
                                if (selected?.structureType === "ordinary") {
                                  const response = await fetch(
                                    "/api/products?accountId=" + nextId,
                                  );
                                  const items =
                                    (await response.json()) as Product[];
                                  const debitProducts = items.filter(
                                    (product) => product.type === "debit_card",
                                  );
                                  setPaymentProducts(debitProducts);
                                  setPaymentProductId(
                                    debitProducts[0]
                                      ? String(debitProducts[0].id)
                                      : "",
                                  );
                                }
                              }}
                            >
                              {accounts.map((a) => (
                                <option key={a.id} value={a.id}>
                                  {a.name}
                                </option>
                              ))}
                            </select>
                          </label>
                          {accounts.find(
                            (account) =>
                              account.id === Number(paymentAccountId),
                          )?.structureType === "ordinary" && (
                            <label
                              className="form-label"
                              style={{ marginTop: 8 }}
                            >
                              Дебетовая карта
                              <select
                                className="pure-select"
                                value={paymentProductId}
                                onChange={(e) =>
                                  setPaymentProductId(e.target.value)
                                }
                              >
                                {paymentProducts.map((product) => (
                                  <option key={product.id} value={product.id}>
                                    {product.name}
                                  </option>
                                ))}
                              </select>
                            </label>
                          )}
                        </>
                      )}
                      <label className="form-label" style={{ marginTop: 8 }}>
                        Дата
                        <DatePicker
                          value={paymentDate}
                          onChange={setPaymentDate}
                        />
                      </label>
                      <div className="form-row" style={{ marginTop: 8 }}>
                        <button
                          className="pure-button"
                          disabled={
                            (paymentMethod !== "cash_atm" &&
                              (!paymentAccountId ||
                                (accounts.find(
                                  (account) =>
                                    account.id === Number(paymentAccountId),
                                )?.structureType === "ordinary" &&
                                  !paymentProductId))) ||
                            !/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(
                              paymentAmount,
                            ) ||
                            toCents(paymentAmount) <= 0n ||
                            toCents(paymentAmount) >
                              toCents(debt.remainingAmount)
                          }
                          onClick={() => void pay()}
                        >
                          Подтвердить платёж
                        </button>
                        <button
                          className="pure-button ghost"
                          onClick={() => setPaymentDebtId(null)}
                        >
                          Отмена
                        </button>
                      </div>
                    </div>
                  </section>
                </div>
              )}
              {historyDebtId === debt.id && (
                <div
                  className="debt-modal-backdrop"
                  onMouseDown={(e) => {
                    if (e.target === e.currentTarget) setHistoryDebtId(null);
                  }}
                >
                  <section
                    className="debt-modal"
                    role="dialog"
                    aria-modal="true"
                    aria-label="История платежей"
                  >
                    <div className="debt-modal-heading">
                      <div>
                        <strong>История платежей</strong>
                        <small>{debt.name}</small>
                      </div>
                      <button
                        type="button"
                        className="pure-button ghost debt-modal-close"
                        aria-label="Закрыть"
                        onClick={() => setHistoryDebtId(null)}
                      >
                        <X size={17} />
                      </button>
                    </div>
                    <div className="empty-note" style={{ marginTop: 12 }}>
                      {(history[debt.id] || []).length
                        ? (history[debt.id] || []).map((p) => (
                            <div className="legend-row" key={p.id}>
                              <span>{p.date}</span>
                              <strong>{money(p.amount)}</strong>
                            </div>
                          ))
                        : "Платежей пока нет."}
                    </div>
                  </section>
                </div>
              )}
            </Panel>
          ))}
        </div>
      )}
      {confirmDeleteId !== null && (
        <ConfirmPopover
          title="Удалить долг?"
          message="Если по нему уже есть платежи, удаление будет запрещено, чтобы сохранить финансовую историю."
          onCancel={() => setConfirmDeleteId(null)}
          onConfirm={() => {
            const id = confirmDeleteId;
            setConfirmDeleteId(null);
            void remove(id);
          }}
        />
      )}
      {error && (
        <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
          {error}
        </p>
      )}
    </div>
  );
}
function moneyCents(v: bigint) {
  const neg = v < 0n;
  const abs = neg ? -v : v;
  return (
    (neg ? "−" : "") +
    new Intl.NumberFormat("ru-RU").format(abs / 100n) +
    "," +
    (abs % 100n).toString().padStart(2, "0") +
    " ₽"
  );
}
export default Debts;
