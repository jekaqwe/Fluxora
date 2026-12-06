import { DatePicker } from "./ui";
import { useEffect, useMemo, useState } from "react";
import {
  ArrowDownLeft,
  ArrowUpRight,
  ArrowLeftRight,
  Plus,
  X,
  Trash2,
  Pencil,
} from "lucide-react";
import { ConfirmPopover, PageHeading, Panel, Stat } from "./ui";
import "./Pure.css";
import RecurringPanel from "./RecurringPanel";
import CSVTools from "./CSVTools";

type OperationType =
  "income" | "expense" | "transfer" | "debt_payment" | "exchange";
type DisplayOperationType = OperationType | "atm";
type CashMovement = {
  id: number;
  type: "withdrawal" | "deposit";
  currency: string;
  accountId?: number;
  amount: string;
  date: string;
  title: string;
};
type Product = {
  id: number;
  accountId: number;
  name: string;
  type: "debit_card" | "credit_card";
};
type Account = {
  id: number;
  name: string;
  type: string;
  structureType: "ordinary" | "savings" | "foreign";
  initialBalance: string;
  currency: string;
  status: string;
  products: Product[];
};
const isSupportedExchangePair = (source: Account, destination: Account) =>
  source.currency !== destination.currency &&
  ["RUB", "USD", "EUR", "CNY"].includes(source.currency) &&
  ["RUB", "USD", "EUR", "CNY"].includes(destination.currency);

const hasDebitProduct = (account: Account) =>
  account.structureType !== "ordinary" ||
  account.products.some((product) => product.type === "debit_card");

const getSourceAccounts = (accounts: Account[], kind: OperationType) =>
  accounts.filter((account) => {
    if (account.status !== "active" || account.currency === "JPY") return false;
    if (kind === "expense") return account.structureType !== "savings";
    if (kind === "debt_payment") {
      return (
        account.currency === "RUB" &&
        account.structureType === "ordinary" &&
        account.products.some((product) => product.type === "debit_card")
      );
    }
    if (kind === "exchange") {
      return (
        account.structureType !== "savings" &&
        ["RUB", "USD", "EUR", "CNY"].includes(account.currency) &&
        hasDebitProduct(account)
      );
    }
    if (kind === "transfer")
      return account.structureType !== "ordinary" || hasDebitProduct(account);
    return account.structureType !== "savings" && hasDebitProduct(account);
  });

const getDestinationAccounts = (
  accounts: Account[],
  kind: OperationType,
  source?: Account,
) =>
  accounts.filter((account) => {
    if (account.status !== "active" || account.currency === "JPY") return false;
    if (kind === "exchange")
      return (
        account.structureType !== "savings" &&
        !!source &&
        isSupportedExchangePair(source, account) &&
        hasDebitProduct(account)
      );
    if (kind === "debt_payment") {
      return (
        account.currency === "RUB" &&
        account.structureType === "ordinary" &&
        account.products.some((product) => product.type === "credit_card")
      );
    }
    if (kind === "transfer") {
      if (!source || account.currency !== source.currency) return false;
      if (account.id === source.id) {
        return (
          account.structureType === "ordinary" &&
          account.products.filter((product) => product.type === "debit_card")
            .length >= 2
        );
      }
      return account.structureType !== "ordinary" || hasDebitProduct(account);
    }
    return false;
  });

const getSourceProducts = (
  account: Account | undefined,
  kind: OperationType,
) =>
  account?.structureType === "ordinary"
    ? account.products.filter(
        (product) => kind === "expense" || product.type === "debit_card",
      )
    : [];

const getDestinationProducts = (
  account: Account | undefined,
  kind: OperationType,
  sourceAccountId?: string,
  sourceProductId?: string,
) => {
  if (account?.structureType !== "ordinary") return [];
  const products = account.products.filter((product) =>
    kind === "debt_payment"
      ? product.type === "credit_card"
      : product.type === "debit_card",
  );
  if (
    kind === "transfer" &&
    String(account.id) === sourceAccountId &&
    sourceProductId
  ) {
    return products.filter((product) => String(product.id) !== sourceProductId);
  }
  return products;
};

type Tx = {
  id: number;
  title: string;
  type: DisplayOperationType;
  amount: string;
  currency?: string;
  bankFee?: string;
  category: string;
  date: string;
  accountId: number;
  transferAccountId?: number;
  productId?: number;
  transferProductId?: number;
  comment: string;
  sourceAmount?: string;
  destinationAmount?: string;
  exchangeRate?: string;
  exchangeSourceRateRUB?: string;
  exchangeDestinationRateRUB?: string;
  sourceCurrency?: string;
  destinationCurrency?: string;
  exchangeRateDate?: string;
};

async function fetchAllTransactions(): Promise<Tx[]> {
  const pageSize = 500;
  const transactions: Tx[] = [];
  for (let offset = 0; ; offset += pageSize) {
    const response = await fetch(`/api/transactions?offset=${offset}`);
    if (!response.ok) throw new Error("Не удалось загрузить операции");
    const page = (await response.json()) as Tx[];
    transactions.push(...page);
    if (page.length < pageSize) return transactions;
  }
}

const hasNonZeroFraction = (value: string) => {
  const fraction = value.replace(",", ".").split(".")[1] || "";
  return /[1-9]/.test(fraction);
};
const cents = (value: string) => {
  const negative = value.startsWith("-");
  const [whole, fraction = ""] = value
    .replace("-", "")
    .replace(",", ".")
    .split(".");
  const result =
    BigInt(whole || "0") * 100n + BigInt((fraction + "00").slice(0, 2));
  return negative ? -result : result;
};
const isPositiveAmount = (value: string) => {
  if (!/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(value)) return false;
  const [whole, fraction = ""] = value.replace(",", ".").split(".");
  return BigInt(whole) * 100n + BigInt((fraction + "00").slice(0, 2)) > 0n;
};
const roundDivide = (numerator: bigint, denominator: bigint) =>
  (numerator + denominator / 2n) / denominator;
const formatMinorUnits = (value: bigint, precision: number) => {
  const scale = 10n ** BigInt(precision);
  const whole = value / scale;
  if (precision === 0) return whole.toString();
  return `${whole}.${(value % scale).toString().padStart(precision, "0")}`;
};
const localDate = (date = new Date()) => {
  const now = date;
  return [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, "0"),
    String(now.getDate()).padStart(2, "0"),
  ].join("-");
};
const typeLabels: Record<DisplayOperationType, string> = {
  income: "Доход",
  expense: "Расход",
  transfer: "Перевод",
  debt_payment: "Погашение задолженности",
  exchange: "Обмен валют",
  atm: "ATM",
};

function Operations() {
  const [items, setItems] = useState<Tx[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [productId, setProductId] = useState("");
  const [transferProductId, setTransferProductId] = useState("");
  const [filter, setFilter] = useState("all");
  const [query, setQuery] = useState("");
  const [showForm, setShowForm] = useState(false);
  const [title, setTitle] = useState("");
  const [amount, setAmount] = useState("");
  const [bankFee, setBankFee] = useState("0");
  const [exchangeRateInfo, setExchangeRateInfo] = useState<{
    rate: string;
    rateDate: string;
    sourceCurrency: string;
    destinationCurrency: string;
    sourceRateRUB: string;
    destinationRateRUB: string;
  } | null>(null);
  const [exchangeRateLoading, setExchangeRateLoading] = useState(false);
  const [exchangeRateError, setExchangeRateError] = useState("");
  const [category, setCategory] = useState("Покупки");
  const [date, setDate] = useState(localDate());
  const [accountId, setAccountId] = useState("");
  const [transferAccountId, setTransferAccountId] = useState("");
  const [kind, setKind] = useState<OperationType>("expense");
  const [comment, setComment] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<number | null>(null);
  const [historyPage, setHistoryPage] = useState(1);
  const [historyPeriod, setHistoryPeriod] = useState<
    "week" | "month" | "year" | "custom"
  >("month");
  const [historyFrom, setHistoryFrom] = useState(
    localDate(new Date(new Date().getFullYear(), new Date().getMonth(), 1)),
  );
  const [historyTo, setHistoryTo] = useState(localDate());
  const pageSize = 20;

  const load = async () => {
    try {
      const [txData, accountResponse, cashResponse, foreignCashResponse] =
        await Promise.all([
          fetchAllTransactions(),
          fetch("/api/accounts"),
          fetch("/api/cash-wallet"),
          fetch("/api/cash-wallet/currency"),
        ]);
      if (
        !accountResponse.ok ||
        !cashResponse.ok ||
        !foreignCashResponse.ok
      )
        throw new Error("Не удалось загрузить финансовые данные");
      const [rawAccounts, cashData, foreignCashData] =
        await Promise.all([
          accountResponse.json(),
          cashResponse.json(),
          foreignCashResponse.json(),
        ]);
      const cashMovements: CashMovement[] = [
        ...(cashData.movements || []),
        ...(foreignCashData.movements || []),
      ];
      const atmOperations: Tx[] = cashMovements.map((movement) => ({
        id: -movement.id,
        title: movement.title,
        type: "atm",
        amount: movement.amount,
        currency: movement.currency || "RUB",
        category: "ATM",
        date: movement.date,
        accountId: movement.accountId || 0,
        comment: movement.type,
      }));
      const productsResponse = await fetch("/api/products");
      if (!productsResponse.ok)
        throw new Error("Не удалось загрузить продукты счетов");
      const allProducts = (await productsResponse.json()) as Product[];
      const accountData: Account[] = rawAccounts.map(
        (account: Omit<Account, "products">) => ({
          ...account,
          products:
            account.structureType === "ordinary"
              ? allProducts.filter((product) => product.accountId === account.id)
              : [],
        }),
      );
      setItems(
        [...txData, ...atmOperations].sort(
          (a, b) => b.date.localeCompare(a.date) || b.id - a.id,
        ),
      );
      setAccounts(accountData);
      const activeAccounts = accountData.filter(
        (account) => account.status === "active",
      );
      if (activeAccounts.length && !accountId) {
        setAccountId(String(activeAccounts[0].id));
        setProductId(String(activeAccounts[0].products[0]?.id || ""));
      }
      if (activeAccounts.length > 1 && !transferAccountId) {
        const secondAccount = activeAccounts.find(
          (account) => account.id !== activeAccounts[0].id,
        );
        setTransferAccountId(String(secondAccount?.id || ""));
        setTransferProductId(String(secondAccount?.products[0]?.id || ""));
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка загрузки");
    }
  };
  useEffect(() => {
    void load();
  }, []);

  useEffect(() => {
    if (kind !== "exchange") {
      setExchangeRateInfo(null);
      setExchangeRateError("");
      setExchangeRateLoading(false);
      return;
    }
    const source = accounts.find((a) => String(a.id) === accountId);
    const destination = accounts.find(
      (a) => String(a.id) === transferAccountId,
    );
    if (!source || !destination || source.currency === destination.currency) {
      setExchangeRateInfo(null);
      setExchangeRateError("");
      setExchangeRateLoading(false);
      return;
    }
    const editedItem =
      editingId === null
        ? undefined
        : items.find((item) => item.id === editingId);
    if (
      editedItem?.type === "exchange" &&
      editedItem.exchangeRate &&
      editedItem.exchangeSourceRateRUB &&
      editedItem.exchangeDestinationRateRUB &&
      editedItem.sourceCurrency === source.currency &&
      editedItem.destinationCurrency === destination.currency
    ) {
      setExchangeRateInfo({
        rate: editedItem.exchangeRate,
        rateDate: editedItem.exchangeRateDate || "",
        sourceCurrency: source.currency,
        destinationCurrency: destination.currency,
        sourceRateRUB: editedItem.exchangeSourceRateRUB,
        destinationRateRUB: editedItem.exchangeDestinationRateRUB,
      });
      setExchangeRateError("");
      setExchangeRateLoading(false);
      return;
    }
    setExchangeRateInfo(null);
    setExchangeRateError("");
    setExchangeRateLoading(true);
    let cancelled = false;
    const controller = new AbortController();
    const timeout = window.setTimeout(() => controller.abort(), 12000);
    const params = new URLSearchParams({
      sourceCurrency: source.currency,
      destinationCurrency: destination.currency,
    });
    fetch(`/api/exchange-rate?${params.toString()}`, {
      signal: controller.signal,
    })
      .then(async (response) => {
        const data = await response.json();
        if (!response.ok)
          throw new Error(data.error || "Не удалось получить курс");
        if (!cancelled) setExchangeRateInfo(data);
      })
      .catch((cause: unknown) => {
        if (cancelled) return;
        setExchangeRateInfo(null);
        setExchangeRateError(
          cause instanceof Error && cause.name === "AbortError"
            ? "Банк России не ответил за 12 секунд. Попробуйте ещё раз."
            : cause instanceof Error
              ? cause.message
              : "Не удалось загрузить курс Банка России.",
        );
      })
      .finally(() => {
        window.clearTimeout(timeout);
        if (!cancelled) setExchangeRateLoading(false);
      });
    return () => {
      cancelled = true;
      window.clearTimeout(timeout);
      controller.abort();
    };
  }, [kind, accountId, transferAccountId, accounts, editingId, items]);

  const historyRange = useMemo(() => {
    const now = new Date();
    const end = localDate(now);
    if (historyPeriod === "custom") return { from: historyFrom, to: historyTo };
    if (historyPeriod === "year")
      return { from: localDate(new Date(now.getFullYear(), 0, 1)), to: end };
    if (historyPeriod === "week") {
      const start = new Date(now.getFullYear(), now.getMonth(), now.getDate());
      start.setDate(start.getDate() - ((start.getDay() + 6) % 7));
      return { from: localDate(start), to: end };
    }
    return {
      from: localDate(new Date(now.getFullYear(), now.getMonth(), 1)),
      to: end,
    };
  }, [historyPeriod, historyFrom, historyTo]);

  const visible = useMemo(
    () =>
      items
        .filter(
          (item) =>
            item.date >= historyRange.from &&
            item.date <= historyRange.to &&
            (filter === "all" || item.type === filter) &&
            (item.title + " " + item.category + " " + item.comment)
              .toLowerCase()
              .includes(query.toLowerCase()),
        )
        .sort((a, b) => b.date.localeCompare(a.date) || b.id - a.id),
    [items, filter, query, historyRange],
  );

  const pageCount = Math.max(1, Math.ceil(visible.length / pageSize));
  const currentPage = Math.min(historyPage, pageCount);
  const paginatedVisible = visible.slice(
    (currentPage - 1) * pageSize,
    currentPage * pageSize,
  );

  const formatCurrencyTotals = (
    operation: "income" | "expense" | "difference",
  ) => {
    const totals = new Map<string, bigint>();
    for (const item of items) {
      const fee =
        item.type === "transfer" || item.type === "exchange"
          ? cents(item.bankFee || "0")
          : 0n;
      if (operation === "income" && item.type !== "income") continue;
      if (operation === "expense" && item.type !== "expense" && fee === 0n)
        continue;
      if (
        operation === "difference" &&
        item.type !== "income" &&
        item.type !== "expense" &&
        fee === 0n
      )
        continue;
      if (item.type === "transfer" || item.type === "exchange") {
        if (fee > 0n) totals.set("RUB", (totals.get("RUB") || 0n) - fee);
        continue;
      }
      const currency =
        accounts.find((account) => account.id === item.accountId)?.currency ||
        "RUB";
      const signedAmount =
        item.type === "expense" ? -cents(item.amount) : cents(item.amount);
      totals.set(currency, (totals.get(currency) || 0n) + signedAmount);
    }
    if (totals.size === 0) return "0 RUB";
    return [...totals.entries()]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([currency, value]) => {
        const precision = currency === "JPY" ? 0 : 2;
        const divisor = 10n ** BigInt(2 - precision);
        const absoluteMinor = (value < 0n ? -value : value) / divisor;
        const scale = 10n ** BigInt(precision);
        const whole = absoluteMinor / scale;
        const fraction =
          precision === 0
            ? ""
            : "," + (absoluteMinor % scale).toString().padStart(precision, "0");
        const sign = value < 0n ? "−" : "";
        return `${sign}${new Intl.NumberFormat("ru-RU").format(whole)}${fraction} ${currency}`;
      })
      .join(" · ");
  };
  const exchangePreview = useMemo(() => {
    const source = accounts.find((a) => String(a.id) === accountId);
    const destination = accounts.find(
      (a) => String(a.id) === transferAccountId,
    );
    if (
      kind !== "exchange" ||
      !source ||
      !destination ||
      !exchangeRateInfo ||
      !isPositiveAmount(amount)
    )
      return null;
    if (source.currency === "JPY" && hasNonZeroFraction(amount)) return null;
    if (!/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(bankFee))
      return null;
    const sourceRateParts = exchangeRateInfo.sourceRateRUB.split(".");
    const destinationRateParts = exchangeRateInfo.destinationRateRUB.split(".");
    const sourceRateScaled =
      BigInt(sourceRateParts[0]) * 10000000000n +
      BigInt((sourceRateParts[1] || "").padEnd(10, "0").slice(0, 10));
    const destinationRateScaled =
      BigInt(destinationRateParts[0]) * 10000000000n +
      BigInt((destinationRateParts[1] || "").padEnd(10, "0").slice(0, 10));
    if (sourceRateScaled <= 0n || destinationRateScaled <= 0n) return null;
    const grossRUBMinor = roundDivide(
      cents(amount) * sourceRateScaled,
      10000000000n,
    );
    const netRUBMinor = grossRUBMinor - cents(bankFee || "0");
    if (netRUBMinor <= 0n) return null;
    const precision = destination.currency === "JPY" ? 0 : 2;
    const destinationScale = precision === 0 ? 100n : 1n;
    const targetMinor = roundDivide(
      netRUBMinor * 10000000000n,
      destinationRateScaled * destinationScale,
    );
    return {
      amount: formatMinorUnits(targetMinor, precision),
      currency: destination.currency,
    };
  }, [
    kind,
    accounts,
    accountId,
    transferAccountId,
    exchangeRateInfo,
    amount,
    bankFee,
  ]);

  const add = async () => {
    setError("");
    setSaving(true);
    try {
      const response = await fetch(
        editingId === null
          ? "/api/transactions"
          : `/api/transactions/${editingId}`,
        {
          method: editingId === null ? "POST" : "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            title,
            type: kind,
            amount: amount.replace(",", "."),
            bankFee:
              kind === "transfer" || kind === "exchange"
                ? bankFee.replace(",", ".")
                : "0",
            category,
            date,
            accountId: Number(accountId),
            transferAccountId:
              kind === "transfer" ||
              kind === "debt_payment" ||
              kind === "exchange"
                ? Number(transferAccountId)
                : 0,
            productId: productId ? Number(productId) : 0,
            transferProductId:
              (kind === "transfer" ||
                kind === "debt_payment" ||
                kind === "exchange") &&
              transferProductId
                ? Number(transferProductId)
                : 0,
            comment,
            ...(editingId === null
              ? { idempotencyKey: crypto.randomUUID() }
              : {}),
          }),
        },
      );
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось сохранить операцию");
      setItems((old) =>
        editingId === null
          ? [data, ...old.filter((item) => item.id !== data.id)]
          : old.map((item) => (item.id === data.id ? data : item)),
      );
      setTitle("");
      setAmount("");
      setBankFee("0");
      setComment("");
      setShowForm(false);
      setEditingId(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка сохранения");
    } finally {
      setSaving(false);
    }
  };

  const beginEdit = (item: Tx) => {
    setEditingId(item.id);
    setTitle(item.title);
    setKind(item.type === "atm" ? "expense" : item.type);
    setAmount(item.sourceAmount || item.amount);
    setBankFee(item.bankFee || "0");
    setCategory(item.category);
    setDate(item.date);
    setAccountId(String(item.accountId));
    setProductId(item.productId ? String(item.productId) : "");
    setTransferProductId(
      item.transferProductId ? String(item.transferProductId) : "",
    );
    setTransferAccountId(
      item.transferAccountId ? String(item.transferAccountId) : "",
    );
    setComment(item.comment);
    setShowForm(true);
  };

  const remove = async (id: number) => {
    try {
      const response = await fetch(`/api/transactions/${id}`, {
        method: "DELETE",
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось удалить операцию");
      setItems((old) => old.filter((item) => item.id !== id));
      setConfirmDeleteId(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка удаления");
    }
  };

  return (
    <div
      className="pure-page"
      style={{ padding: 16, display: "flex", flexDirection: "column", gap: 16 }}
    >
      <PageHeading
        title="Операции"
        subtitle="Доходы, расходы и переводы между счетами"
        action={
          <button
            className="pure-button"
            onClick={() => setShowForm((v) => !v)}
          >
            <Plus size={16} />
            Добавить операцию
          </button>
        }
      />
      <div className="pure-grid three">
        <Stat
          label="Доходы"
          value={formatCurrencyTotals("income")}
          tone="mint"
          icon={<ArrowDownLeft size={17} />}
        />
        <Stat
          label="Расходы"
          value={formatCurrencyTotals("expense")}
          tone="violet"
          icon={<ArrowUpRight size={17} />}
        />
        <Stat
          label="Разница"
          value={formatCurrencyTotals("difference")}
          change="По валютам, без учёта переводов"
        />
      </div>
      {showForm && (
        <div
          className="operation-modal-backdrop"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) {
              setShowForm(false);
              setEditingId(null);
            }
          }}
        >
          <Panel
            title={
              editingId === null ? "Новая операция" : "Редактирование операции"
            }
            className="form-panel operation-modal"
          >
            {accounts.length === 0 ? (
              <div className="empty-note">
                Сначала создайте хотя бы один счёт в разделе «Счета».
              </div>
            ) : (
              <>
                <div className="pure-grid three">
                  <label className="form-label">
                    Тип
                    <select
                      className="pure-select"
                      value={kind}
                      onChange={(e) => {
                        const nextKind = e.target.value as OperationType;
                        setKind(nextKind);
                        const eligibleSources = getSourceAccounts(
                          accounts,
                          nextKind,
                        );
                        const source =
                          eligibleSources.find(
                            (account) => String(account.id) === accountId,
                          ) || eligibleSources[0];
                        setAccountId(String(source?.id || ""));
                        const sourceProduct = getSourceProducts(
                          source,
                          nextKind,
                        )[0];
                        setProductId(String(sourceProduct?.id || ""));
                        const eligibleDestinations = getDestinationAccounts(
                          accounts,
                          nextKind,
                          source,
                        );
                        const destination =
                          eligibleDestinations.find(
                            (account) =>
                              String(account.id) === transferAccountId,
                          ) || eligibleDestinations[0];
                        setTransferAccountId(String(destination?.id || ""));
                        setTransferProductId(
                          String(
                            getDestinationProducts(
                              destination,
                              nextKind,
                              String(source?.id || ""),
                              String(sourceProduct?.id || ""),
                            )[0]?.id || "",
                          ),
                        );
                        if (nextKind !== "exchange") setExchangeRateInfo(null);
                        if (
                          nextKind === "transfer" &&
                          source?.currency !== "RUB"
                        )
                          setBankFee("0");
                      }}
                    >
                      {Object.entries(typeLabels)
                        .filter(
                          ([key]) =>
                            key !== "debt_payment" || kind === "debt_payment",
                        )
                        .map(([key, label]) => (
                          <option key={key} value={key}>
                            {label}
                          </option>
                        ))}
                    </select>
                  </label>
                  <label className="form-label">
                    Название
                    <input
                      className="pure-input"
                      value={title}
                      onChange={(e) => setTitle(e.target.value)}
                      maxLength={160}
                      placeholder="Например, Продукты"
                    />
                  </label>
                  <label className="form-label">
                    Сумма,{" "}
                    {accounts.find((a) => String(a.id) === accountId)
                      ?.currency || "RUB"}
                    <input
                      className="pure-input"
                      inputMode={
                        accounts.find((a) => String(a.id) === accountId)
                          ?.currency === "JPY"
                          ? "numeric"
                          : "decimal"
                      }
                      value={amount}
                      onChange={(e) => setAmount(e.target.value)}
                      placeholder="0.00"
                    />
                  </label>
                  {accounts.find((a) => String(a.id) === accountId)
                    ?.currency === "JPY" &&
                    hasNonZeroFraction(amount) && (
                      <p
                        className="negative"
                        style={{ gridColumn: "1 / -1", margin: 0 }}
                      >
                        Для исходной суммы в JPY допускается только целое число.
                      </p>
                    )}
                  {(kind === "exchange" ||
                    (kind === "transfer" &&
                      accounts.find((a) => String(a.id) === accountId)
                        ?.currency === "RUB")) && (
                    <label className="form-label">
                      Комиссия банка, ₽
                      <input
                        className="pure-input"
                        inputMode="decimal"
                        value={bankFee}
                        onChange={(e) => setBankFee(e.target.value)}
                        placeholder="0.00"
                      />
                    </label>
                  )}
                  {kind === "exchange" && (
                    <div
                      className="empty-note"
                      style={{ gridColumn: "1 / -1" }}
                    >
                      {exchangeRateInfo
                        ? `Курс ЦБ: 1 ${exchangeRateInfo.sourceCurrency} = ${exchangeRateInfo.rate} ${exchangeRateInfo.destinationCurrency} · дата курса ${exchangeRateInfo.rateDate}. Комиссия учитывается в рублях.`
                        : exchangeRateError ||
                          (exchangeRateLoading
                            ? "Загружаем официальный курс Банка России…"
                            : "Выберите счета в разных валютах для загрузки курса.")}
                      {exchangePreview && (
                        <strong style={{ display: "block", marginTop: 6 }}>
                          Ожидаемое зачисление: {exchangePreview.amount}{" "}
                          {exchangePreview.currency}
                        </strong>
                      )}
                    </div>
                  )}
                  <label className="form-label">
                    Категория
                    <input
                      className="pure-input"
                      value={category}
                      onChange={(e) => setCategory(e.target.value)}
                      maxLength={80}
                    />
                  </label>
                  <label className="form-label">
                    Дата
                    <DatePicker value={date} onChange={setDate} />
                  </label>
                  <label className="form-label">
                    {kind === "transfer" ||
                    kind === "debt_payment" ||
                    kind === "exchange"
                      ? "С какого счёта"
                      : "Счёт"}
                    <select
                      className="pure-select"
                      value={accountId}
                      onChange={(e) => {
                        setAccountId(e.target.value);
                        const next = accounts.find(
                          (a) => String(a.id) === e.target.value,
                        );
                        const sourceProduct = getSourceProducts(next, kind)[0];
                        setProductId(String(sourceProduct?.id || ""));
                        const destinations = getDestinationAccounts(
                          accounts,
                          kind,
                          next,
                        );
                        const destination =
                          destinations.find(
                            (a) => String(a.id) === transferAccountId,
                          ) || destinations[0];
                        setTransferAccountId(String(destination?.id || ""));
                        setTransferProductId(
                          String(
                            getDestinationProducts(
                              destination,
                              kind,
                              String(next?.id || ""),
                              String(sourceProduct?.id || ""),
                            )[0]?.id || "",
                          ),
                        );
                        if (kind === "transfer" && next?.currency !== "RUB")
                          setBankFee("0");
                      }}
                    >
                      {getSourceAccounts(accounts, kind).map((a) => (
                        <option key={a.id} value={a.id}>
                          {a.name}
                        </option>
                      ))}
                    </select>
                  </label>
                  {accounts.find((a) => String(a.id) === accountId)
                    ?.structureType === "ordinary" && (
                    <label className="form-label">
                      Продукт
                      <select
                        className="pure-select"
                        value={productId}
                        onChange={(e) => {
                          const nextProductId = e.target.value;
                          setProductId(nextProductId);
                          const destination = accounts.find(
                            (a) => String(a.id) === transferAccountId,
                          );
                          const options = getDestinationProducts(
                            destination,
                            kind,
                            accountId,
                            nextProductId,
                          );
                          if (
                            !options.some(
                              (product) =>
                                String(product.id) === transferProductId,
                            )
                          ) {
                            setTransferProductId(String(options[0]?.id || ""));
                          }
                        }}
                      >
                        <option value="">Выберите продукт</option>
                        {getSourceProducts(
                          accounts.find((a) => String(a.id) === accountId),
                          kind,
                        ).map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.name}
                            {p.type === "credit_card" ? " · кредитная" : ""}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  {(kind === "transfer" ||
                    kind === "debt_payment" ||
                    kind === "exchange") && (
                    <label className="form-label">
                      На какой счёт
                      <select
                        className="pure-select"
                        value={transferAccountId}
                        onChange={(e) => {
                          setTransferAccountId(e.target.value);
                          const next = accounts.find(
                            (a) => String(a.id) === e.target.value,
                          );
                          setTransferProductId(
                            String(
                              getDestinationProducts(
                                next,
                                kind,
                                accountId,
                                productId,
                              )[0]?.id || "",
                            ),
                          );
                        }}
                      >
                        {getDestinationAccounts(
                          accounts,
                          kind,
                          accounts.find((a) => String(a.id) === accountId),
                        ).map((a) => (
                          <option key={a.id} value={a.id}>
                            {a.name}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  {(kind === "transfer" ||
                    kind === "debt_payment" ||
                    kind === "exchange") &&
                    accounts.find((a) => String(a.id) === transferAccountId)
                      ?.structureType === "ordinary" && (
                      <label className="form-label">
                        Продукт получения
                        <select
                          className="pure-select"
                          value={transferProductId}
                          onChange={(e) => setTransferProductId(e.target.value)}
                        >
                          <option value="">Выберите продукт</option>
                          {getDestinationProducts(
                            accounts.find(
                              (a) => String(a.id) === transferAccountId,
                            ),
                            kind,
                            accountId,
                            productId,
                          ).map((p) => (
                            <option key={p.id} value={p.id}>
                              {p.name}
                            </option>
                          ))}
                        </select>
                      </label>
                    )}
                  <label className="form-label">
                    Комментарий
                    <input
                      className="pure-input"
                      value={comment}
                      onChange={(e) => setComment(e.target.value)}
                      maxLength={1000}
                    />
                  </label>
                </div>
                <div className="form-row" style={{ marginTop: 14 }}>
                  <button
                    className="pure-button"
                    disabled={
                      saving ||
                      !title.trim() ||
                      !isPositiveAmount(amount) ||
                      (accounts.find((a) => String(a.id) === accountId)
                        ?.currency === "JPY" &&
                        hasNonZeroFraction(amount)) ||
                      (accounts.find((a) => String(a.id) === accountId)
                        ?.structureType === "ordinary" &&
                        !productId) ||
                      ((kind === "transfer" ||
                        kind === "debt_payment" ||
                        kind === "exchange") &&
                        (!transferAccountId ||
                          (kind === "exchange" &&
                            transferAccountId === accountId) ||
                          (kind === "transfer" &&
                            transferAccountId === accountId &&
                            (!productId ||
                              !transferProductId ||
                              productId === transferProductId)) ||
                          (accounts.find(
                            (a) => String(a.id) === transferAccountId,
                          )?.structureType === "ordinary" &&
                            !transferProductId)))
                    }
                    onClick={() => void add()}
                  >
                    {saving
                      ? "Сохранение…"
                      : editingId === null
                        ? "Сохранить операцию"
                        : "Сохранить изменения"}
                  </button>
                  <button
                    className="pure-button ghost"
                    onClick={() => {
                      setShowForm(false);
                      setEditingId(null);
                    }}
                  >
                    <X size={15} />
                    Отмена
                  </button>
                </div>
              </>
            )}
          </Panel>
        </div>
      )}
      <div className="operations-tools-grid">
        <RecurringPanel accounts={accounts} />
        <CSVTools accounts={accounts} onImported={() => void load()} />
      </div>
      <Panel title="История операций" subtitle={`${visible.length} записей`}>
        <div
          className="form-row"
          style={{
            justifyContent: "space-between",
            marginBottom: 16,
            flexWrap: "wrap",
          }}
        >
          <div className="filter-pills">
            {[
              ["all", "Все"],
              ["income", "Доходы"],
              ["expense", "Расходы"],
              ["transfer", "Переводы"],
              ["atm", "ATM"],
            ].map(([key, label]) => (
              <button
                key={key}
                className={`filter-pill ${filter === key ? "active" : ""}`}
                onClick={() => {
                  setFilter(key);
                  setHistoryPage(1);
                }}
              >
                {label}
              </button>
            ))}
          </div>
          <input
            className="pure-input"
            style={{ maxWidth: 240 }}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setHistoryPage(1);
            }}
            placeholder="Поиск по операциям"
          />
        </div>
        <div className="analytics-filter-group operations-history-period">
          <span className="analytics-filter-label">ПЕРИОД</span>
          <div className="filter-pills analytics-period-pills">
            {(
              [
                ["week", "Неделя"],
                ["month", "Месяц"],
                ["year", "Год"],
                ["custom", "Период"],
              ] as ["week" | "month" | "year" | "custom", string][]
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                className={`filter-pill ${historyPeriod === key ? "active" : ""}`}
                onClick={() => {
                  setHistoryPeriod(key);
                  setHistoryPage(1);
                }}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
        {historyPeriod === "custom" && (
          <div className="form-row analytics-custom-range operations-history-date-range">
            <DatePicker
              label="С даты"
              value={historyFrom}
              max={historyTo}
              onChange={(value) => {
                setHistoryFrom(value);
                setHistoryPage(1);
              }}
            />
            <DatePicker
              label="По дату"
              value={historyTo}
              min={historyFrom}
              onChange={(value) => {
                setHistoryTo(value);
                setHistoryPage(1);
              }}
            />
          </div>
        )}
        <div className="transaction-list operations-history-list">
          {paginatedVisible.map((item) => {
            const isIncome =
              item.type === "income" ||
              (item.type === "atm" && item.comment === "withdrawal");
            const isTransfer =
              item.type === "transfer" ||
              item.type === "debt_payment" ||
              item.type === "exchange";
            const sourceAccount = accounts.find((a) => a.id === item.accountId);
            const destinationAccount = accounts.find(
              (a) => a.id === item.transferAccountId,
            );
            const account = sourceAccount?.name || "Счёт";
            const destination = destinationAccount?.name;
            const sourceProduct = sourceAccount?.products.find(
              (p) => p.id === item.productId,
            );
            const destinationProduct = destinationAccount?.products.find(
              (p) => p.id === item.transferProductId,
            );
            const canEdit =
              item.type !== "atm" &&
              item.type !== "debt_payment" &&
              sourceAccount?.status === "active" &&
              (!item.transferAccountId ||
                destinationAccount?.status === "active");
            const sourceLabel =
              account + (sourceProduct ? " · " + sourceProduct.name : "");
            const destinationLabel =
              (destination || "счёт") +
              (destinationProduct ? " · " + destinationProduct.name : "");
            const Icon = isIncome
              ? ArrowDownLeft
              : isTransfer
                ? ArrowLeftRight
                : ArrowUpRight;
            return (
              <div className="transaction-row" key={item.id}>
                <span
                  className={`transaction-icon ${isIncome ? "mint" : isTransfer ? "violet" : ""}`}
                >
                  <Icon size={16} />
                </span>
                <span className="transaction-copy">
                  <strong>{item.title}</strong>
                  <small>
                    {item.date} · {item.category} ·{" "}
                    {item.type === "atm"
                      ? item.comment === "withdrawal"
                        ? "Снятие наличных"
                        : "Пополнение наличных"
                      : typeLabels[item.type]}
                    {item.bankFee && Number(item.bankFee) > 0
                      ? ` · Комиссия ${item.bankFee} ₽`
                      : ""}
                    {item.type === "exchange" && item.exchangeRate
                      ? ` · Курс: 1 ${item.sourceCurrency} = ${item.exchangeRate} ${item.destinationCurrency} · ${item.exchangeRateDate}`
                      : ""}{" "}
                    ·{" "}
                    {isTransfer
                      ? sourceLabel + " → " + destinationLabel
                      : sourceLabel}
                  </small>
                </span>
                <strong
                  className={`transaction-amount ${isIncome ? "positive" : isTransfer ? "" : "negative"}`}
                >
                  {isIncome ? "+" : isTransfer ? "↔ " : "−"}
                  {item.type === "exchange"
                    ? `${item.sourceAmount} ${item.sourceCurrency} → ${item.destinationAmount} ${item.destinationCurrency}`
                    : `${item.amount} ${item.currency || sourceAccount?.currency || "RUB"}`}
                </strong>
                {canEdit && (
                  <button
                    type="button"
                    className="pure-button ghost operation-edit-button"
                    aria-label="Изменить операцию"
                    onClick={() => beginEdit(item)}
                  >
                    <Pencil size={14} />
                  </button>
                )}
                {item.type !== "atm" && item.type !== "debt_payment" && (
                  <button
                    type="button"
                    className="pure-button ghost operation-delete-button"
                    aria-label="Удалить операцию"
                    onClick={() => setConfirmDeleteId(item.id)}
                  >
                    <Trash2 size={12} />
                  </button>
                )}
              </div>
            );
          })}
          {visible.length === 0 && (
            <div className="empty-note">
              Операций по выбранным условиям не найдено.
            </div>
          )}
        </div>
        {visible.length > 0 && (
          <div className="operations-pagination">
            <button
              type="button"
              className="pure-button ghost"
              disabled={currentPage === 1}
              onClick={() => setHistoryPage(currentPage - 1)}
            >
              Назад
            </button>
            <span>
              Страница {currentPage} из {pageCount}
            </span>
            <button
              type="button"
              className="pure-button ghost"
              disabled={currentPage === pageCount}
              onClick={() => setHistoryPage(currentPage + 1)}
            >
              Вперёд
            </button>
          </div>
        )}
      </Panel>
      {confirmDeleteId !== null && (
        <ConfirmPopover
          title="Удалить операцию?"
          message="Операция будет удалена из истории."
          onCancel={() => setConfirmDeleteId(null)}
          onConfirm={() => void remove(confirmDeleteId)}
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
export default Operations;
