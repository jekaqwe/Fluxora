import { useEffect, useMemo, useRef, useState } from "react";
import {
  WalletCards,
  Plus,
  CreditCard,
  Pencil,
  Trash2,
  ChevronDown,
  Check,
} from "lucide-react";
import { ConfirmPopover, PageHeading, Panel } from "./ui";
import "./Pure.css";

type StructureType = "ordinary" | "savings" | "foreign" | "credit";
type Currency = "RUB" | "USD" | "EUR" | "CNY";
type Account = {
  id: number;
  name: string;
  bankName?: string;
  type: string;
  structureType: StructureType;
  initialBalance: string;
  currentBalance: string;
  currency: Currency;
  icon: string;
  color: string;
  status: "active" | "archived";
  createdAt: string;
};
type CashMovement = {
  id: number;
  type: "withdrawal" | "deposit";
  currency?: Currency;
  accountId?: number;
  productId?: number;
  amount: string;
  date: string;
  title: string;
};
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
type Product = {
  id: number;
  accountId: number;
  name: string;
  type: "debit_card" | "credit_card";
  initialBalance: string;
  currentBalance: string;
  creditLimit: string;
  creditDebt: string;
  availableCredit: string;
  icon: string;
  color: string;
};

const structureLabels: Record<StructureType, string> = {
  ordinary: "Обычный счёт",
  savings: "Накопительный счёт",
  foreign: "Иностранный счёт",
  credit: "Кредитный счёт",
};
const currencyOptions: Currency[] = ["RUB", "USD", "EUR", "CNY"];
const cashCurrencyOrder: Currency[] = ["RUB", "USD", "EUR", "CNY"];
const russianBanks = [
  "СберБанк",
  "Т-Банк",
  "ВТБ",
  "Альфа-Банк",
  "ПСБ",
  "Газпромбанк",
  "Россельхозбанк",
  "Совкомбанк",
  "Почта Банк",
  "ОТП Банк",
  "Уралсиб",
  "Райффайзенбанк",
  "Ренессанс Банк",
  "OZON Банк",
  "Яндекс Банк",
];
const normalizeBankName = (value: string) =>
  value
    .toLocaleLowerCase("ru-RU")
    .replace(/ё/g, "е")
    .replace(/[^a-zа-я0-9]/g, "");
const bankAliases: Record<string, string> = {
  сбербанк: "СберБанк",
  сбербанкроссии: "СберБанк",
  sberbank: "СберБанк",
  sber: "СберБанк",
  втб: "ВТБ",
  втббанк: "ВТБ",
  vtb: "ВТБ",
  тбанк: "Т-Банк",
  тинькофф: "Т-Банк",
  тинькоффбанк: "Т-Банк",
  tbank: "Т-Банк",
  tinkoff: "Т-Банк",
  альфа: "Альфа-Банк",
  альфабанк: "Альфа-Банк",
  alfa: "Альфа-Банк",
  alfabank: "Альфа-Банк",
  псб: "ПСБ",
  промсвязьбанк: "ПСБ",
  промсвязь: "ПСБ",
  psb: "ПСБ",
  газпромбанк: "Газпромбанк",
  газпром: "Газпромбанк",
  gazprombank: "Газпромбанк",
  россельхозбанк: "Россельхозбанк",
  россельхоз: "Россельхозбанк",
  rshb: "Россельхозбанк",
  совкомбанк: "Совкомбанк",
  совком: "Совкомбанк",
  sovcombank: "Совкомбанк",
  почтабанк: "Почта Банк",
  почта: "Почта Банк",
  postbank: "Почта Банк",
  отпбанк: "ОТП Банк",
  отп: "ОТП Банк",
  otpbank: "ОТП Банк",
  уралсиб: "Уралсиб",
  uralsib: "Уралсиб",
  райффайзенбанк: "Райффайзенбанк",
  райффайзен: "Райффайзенбанк",
  raiffeisen: "Райффайзенбанк",
  ренессансбанк: "Ренессанс Банк",
  ренессанс: "Ренессанс Банк",
  renaissance: "Ренессанс Банк",
  ozonбанк: "OZON Банк",
  ozon: "OZON Банк",
  озонбанк: "OZON Банк",
  озон: "OZON Банк",
  яндексбанк: "Яндекс Банк",
  яндекс: "Яндекс Банк",
  yandexbank: "Яндекс Банк",
};
const isSupportedBank = (value: string) =>
  !!bankAliases[normalizeBankName(value)];
const isValidAmount = (value: string) =>
  /^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(value);
const parseCents = (value: string) => {
  const negative = value.startsWith("-");
  const [whole, fraction = ""] = value.replace("-", "").split(".");
  const amount =
    BigInt(whole || "0") * 100n + BigInt((fraction + "00").slice(0, 2));
  return negative ? -amount : amount;
};
const formatCents = (value: bigint, currency: string = "RUB") => {
  const negative = value < 0n;
  const absolute = negative ? -value : value;
  const whole = currency === "JPY" ? absolute / 100n : absolute / 100n;
  const fraction =
    currency === "JPY"
      ? ""
      : "," + (absolute % 100n).toString().padStart(2, "0");
  return (
    (negative ? "−" : "") +
    new Intl.NumberFormat("ru-RU").format(whole) +
    fraction +
    " " +
    currency
  );
};
const formatMoney = (value: string, currency: string = "RUB") =>
  formatCents(parseCents(value), currency);

function Accounts() {
  const [items, setItems] = useState<Account[]>([]);
  const [products, setProducts] = useState<Record<number, Product[]>>({});
  const [creditProducts, setCreditProducts] = useState<CreditProduct[]>([]);
  const [creditProductType, setCreditProductType] = useState("cash_loan");
  const [creditExisting, setCreditExisting] = useState(false);
  const [creditPrincipal, setCreditPrincipal] = useState("0");
  const [creditInitialDebt, setCreditInitialDebt] = useState("0");
  const [creditMonthlyPayment, setCreditMonthlyPayment] = useState("0");
  const [cashBalances, setCashBalances] = useState<Record<string, string>>({
    RUB: "0",
    USD: "0",
    EUR: "0",
    CNY: "0",
  });
  const [cashCurrency, setCashCurrency] = useState<Currency>("RUB");
  const [cashMovements, setCashMovements] = useState<CashMovement[]>([]);
  const [cashType, setCashType] = useState<"withdrawal" | "deposit">(
    "withdrawal",
  );
  const [cashAccountId, setCashAccountId] = useState("");
  const [cashProductId, setCashProductId] = useState("");
  const [cashAmount, setCashAmount] = useState("");
  const [cashTitle, setCashTitle] = useState("");
  const [repayTarget, setRepayTarget] = useState<Product | null>(null);
  const [repaySourceId, setRepaySourceId] = useState("");
  const [repayAmount, setRepayAmount] = useState("");
  const [name, setName] = useState("");
  const [bankName, setBankName] = useState("");
  const [bankQuery, setBankQuery] = useState("");
  const [bankMenuOpen, setBankMenuOpen] = useState(false);
  const bankPickerRef = useRef<HTMLDivElement>(null);
  const [editingAccount, setEditingAccount] = useState<Account | null>(null);
  const [structureType, setStructureType] = useState<StructureType>("ordinary");
  const [currency, setCurrency] = useState<Currency>("RUB");
  const [balance, setBalance] = useState("0");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [productAccountId, setProductAccountId] = useState<number | null>(null);
  const [productName, setProductName] = useState("");
  const [productType, setProductType] = useState<Product["type"]>("debit_card");
  const [productBalance, setProductBalance] = useState("0");
  const [creditLimit, setCreditLimit] = useState("0");
  const [creditDebt, setCreditDebt] = useState("0");
  const [editingProduct, setEditingProduct] = useState<Product | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<number | null>(null);
  const [confirmDeleteAccountId, setConfirmDeleteAccountId] = useState<
    number | null
  >(null);
  const [accountFormOpen, setAccountFormOpen] = useState(false);
  const [cashMenuOpen, setCashMenuOpen] = useState(false);
  const [cashHistoryOpen, setCashHistoryOpen] = useState(false);
  const [cashHistoryPage, setCashHistoryPage] = useState(0);
  const filteredBanks = useMemo(() => {
    const query = normalizeBankName(bankQuery);
    return russianBanks.filter(
      (bank) => !query || normalizeBankName(bank).includes(query),
    );
  }, [bankQuery]);

  useEffect(() => {
    if (!bankMenuOpen) return;
    const closeOutside = (event: PointerEvent) => {
      if (!bankPickerRef.current?.contains(event.target as Node)) {
        setBankMenuOpen(false);
        setBankQuery("");
      }
    };
    const closeEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setBankMenuOpen(false);
        setBankQuery("");
      }
    };
    document.addEventListener("pointerdown", closeOutside);
    document.addEventListener("keydown", closeEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOutside);
      document.removeEventListener("keydown", closeEscape);
    };
  }, [bankMenuOpen]);

  const load = async () => {
    try {
      const response = await fetch("/api/accounts");
      if (!response.ok) throw new Error("Не удалось загрузить счета");
      const accounts: Account[] = await response.json();
      setItems(accounts);
      const creditResponse = await fetch("/api/credit-products");
      if (!creditResponse.ok)
        throw new Error("Не удалось загрузить кредитные продукты");
      setCreditProducts(await creditResponse.json());
      const productsResponse = await fetch("/api/products");
      if (!productsResponse.ok)
        throw new Error("Не удалось загрузить банковские продукты");
      const allProducts = (await productsResponse.json()) as Product[];
      const loadedProducts = Object.fromEntries(
        accounts
          .filter((account) => account.structureType === "ordinary")
          .map((account) => [
            account.id,
            allProducts.filter((product) => product.accountId === account.id),
          ]),
      );
      setProducts(loadedProducts);
      const [cashResponse, foreignCashResponse] = await Promise.all([
        fetch("/api/cash-wallet"),
        fetch("/api/cash-wallet/currency"),
      ]);
      if (!cashResponse.ok || !foreignCashResponse.ok)
        throw new Error("Не удалось загрузить кошельки наличных");
      const [cashData, foreignCashData] = await Promise.all([
        cashResponse.json(),
        foreignCashResponse.json(),
      ]);
      setCashBalances({
        RUB: cashData.balance || "0",
        ...(foreignCashData.balances || {}),
      });
      setCashMovements(
        [
          ...(cashData.movements || []),
          ...(foreignCashData.movements || []),
        ].sort((x, y) => y.date.localeCompare(x.date) || y.id - x.id),
      );
      if (!cashAccountId) {
        const firstCashAccount = accounts.find(
          (account) =>
            account.currency === "RUB" &&
            account.status === "active" &&
            account.structureType === "ordinary" &&
            (loadedProducts[account.id] || []).some(
              (product) => product.type === "debit_card",
            ),
        );
        if (firstCashAccount) {
          setCashAccountId(String(firstCashAccount.id));
          setCashProductId(
            String(
              (loadedProducts[firstCashAccount.id] || []).find(
                (product) => product.type === "debit_card",
              )?.id || "",
            ),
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

  const resetAccountForm = () => {
    setAccountFormOpen(false);
    setEditingAccount(null);
    setName("");
    setBankName("");
    setStructureType("ordinary");
    setCurrency("RUB");
    setBalance("0");
    setCreditExisting(false);
    setCreditProductType("cash_loan");
    setCreditPrincipal("0");
    setCreditInitialDebt("0");
    setCreditMonthlyPayment("0");
  };

  const beginEditAccount = (account: Account) => {
    setAccountFormOpen(true);
    setEditingAccount(account);
    setName(account.name);
    setBankName(account.bankName || "");
    setStructureType(account.structureType);
    setCurrency(account.currency);
    setBalance(account.initialBalance);
    setError("");
  };

  const saveAccount = async () => {
    setError("");
    setSaving(true);
    try {
      const isCredit = structureType === "credit" && !editingAccount;
      const creditTypeNames: Record<string, string> = {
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
      };
      const defaultAccountName =
        structureType === "foreign"
          ? currency
          : structureType === "savings"
            ? "Накопительный счёт"
            : structureType === "credit"
              ? creditTypeNames[creditProductType] || "Кредит"
              : "Счёт";
      const accountName = name.trim() || defaultAccountName;
      const response = await fetch(
        isCredit
          ? "/api/credit-products"
          : editingAccount
            ? `/api/accounts/${editingAccount.id}`
            : "/api/accounts",
        {
          method: editingAccount ? "PATCH" : "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(
            isCredit
              ? {
                  name: name.trim() || defaultAccountName,
                  bankName,
                  productType: creditProductType,
                  principal: creditPrincipal.replace(",", "."),
                  debt: (creditExisting
                    ? creditInitialDebt
                    : creditPrincipal
                  ).replace(",", "."),
                  monthlyPayment: creditMonthlyPayment.replace(",", "."),
                }
              : {
                  name: accountName,
                  bankName,
                  type:
                    editingAccount?.type ||
                    (structureType === "savings" ? "savings" : "bank"),
                  structureType,
                  currency: structureType === "foreign" ? currency : "RUB",
                  initialBalance:
                    structureType === "ordinary"
                      ? "0"
                      : balance.replace(",", "."),
                },
          ),
        },
      );
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось сохранить счёт");
      const wasNewOrdinary = !editingAccount && structureType === "ordinary";
      const newAccountId = data.id as number;
      resetAccountForm();
      await load();
      if (wasNewOrdinary) setProductAccountId(newAccountId);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка сохранения счёта");
    } finally {
      setSaving(false);
    }
  };

  const resetProductForm = () => {
    setProductAccountId(null);
    setEditingProduct(null);
    setProductName("");
    setProductType("debit_card");
    setProductBalance("0");
    setCreditLimit("0");
    setCreditDebt("0");
  };

  const saveProduct = async () => {
    if (productAccountId === null) return;
    setError("");
    setSaving(true);
    try {
      const payload = {
        accountId: productAccountId,
        name:
          productName.trim() ||
          (productType === "debit_card"
            ? "Дебетовая карта"
            : "Кредитная карта"),
        type: productType,
        initialBalance:
          productType === "debit_card" ? productBalance.replace(",", ".") : "0",
        creditLimit:
          productType === "credit_card" ? creditLimit.replace(",", ".") : "0",
        creditDebt:
          productType === "credit_card" ? creditDebt.replace(",", ".") : "0",
      };
      const response = await fetch(
        editingProduct ? `/api/products/${editingProduct.id}` : "/api/products",
        {
          method: editingProduct ? "PATCH" : "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        },
      );
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось сохранить продукт");
      resetProductForm();
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка сохранения продукта");
    } finally {
      setSaving(false);
    }
  };

  const beginEditProduct = (product: Product) => {
    setEditingProduct(product);
    setProductAccountId(product.accountId);
    setProductName(product.name);
    setProductType(product.type);
    setProductBalance(product.initialBalance);
    setCreditLimit(product.creditLimit);
    setCreditDebt(product.creditDebt);
  };

  const beginRepayment = (target: Product) => {
    const source = Object.values(products)
      .flat()
      .find(
        (product) =>
          product.type === "debit_card" &&
          product.id !== target.id &&
          items.some(
            (account) =>
              account.id === product.accountId &&
              account.currency === "RUB" &&
              account.status === "active",
          ),
      );
    setRepayTarget(target);
    setRepaySourceId(source ? `product:${source.id}` : "");
    setRepayAmount("");
  };

  const submitRepayment = async () => {
    if (!repayTarget || !repaySourceId) return;
    const sourceID = Number(repaySourceId.replace("product:", ""));
    const sourceProduct = Object.values(products)
      .flat()
      .find((product) => product.id === sourceID);
    const sourceAccount = items.find(
      (account) =>
        account.id === sourceProduct?.accountId &&
        account.structureType === "ordinary" &&
        account.currency === "RUB" &&
        account.status === "active",
    );
    if (!sourceAccount || !sourceProduct || sourceProduct.type !== "debit_card")
      return;
    setError("");
    setSaving(true);
    try {
      const response = await fetch("/api/transactions", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title: "Погашение задолженности",
          type: "debt_payment",
          amount: repayAmount.replace(",", "."),
          category: "Погашение кредита",
          date: new Date().toISOString().slice(0, 10),
          accountId: sourceAccount.id,
          transferAccountId: repayTarget.accountId,
          productId: sourceProduct?.id || 0,
          transferProductId: repayTarget.id,
          comment: "",
          idempotencyKey: crypto.randomUUID(),
        }),
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось погасить задолженность");
      setRepayTarget(null);
      setRepaySourceId("");
      setRepayAmount("");
      await load();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Ошибка погашения задолженности",
      );
    } finally {
      setSaving(false);
    }
  };

  const moveCash = async (): Promise<boolean> => {
    setError("");
    setSaving(true);
    try {
      const response = await fetch(
        cashCurrency === "RUB"
          ? "/api/cash-wallet"
          : "/api/cash-wallet/currency",
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            type: cashType,
            currency: cashCurrency,
            accountId: Number(cashAccountId),
            productId: Number(cashProductId) || 0,
            amount: cashAmount.replace(",", "."),
            date: new Date().toISOString().slice(0, 10),
            title:
              cashTitle.trim() ||
              (cashType === "withdrawal"
                ? "Снятие наличных"
                : "Внесение наличных"),
            idempotencyKey: crypto.randomUUID(),
          }),
        },
      );
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось выполнить движение наличных");
      setCashAmount("");
      setCashTitle("");
      await load();
      return true;
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка движения наличных");
      return false;
    } finally {
      setSaving(false);
    }
  };

  const deleteProduct = async (id: number) => {
    try {
      const response = await fetch(`/api/products/${id}`, { method: "DELETE" });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось удалить продукт");
      setConfirmDeleteId(null);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка удаления продукта");
    }
  };

  const deleteAccount = async (id: number) => {
    setError("");
    try {
      const response = await fetch(`/api/accounts/${id}`, { method: "DELETE" });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось удалить счёт");
      setConfirmDeleteAccountId(null);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка удаления счёта");
      setConfirmDeleteAccountId(null);
    }
  };

  const currencyTotals = useMemo(() => {
    const totals = new Map<Currency, bigint>();
    for (const item of items.filter((account) => account.status === "active")) {
      if (item.structureType === "credit") continue;
      const accountBalance =
        item.structureType === "ordinary"
          ? (products[item.id] || [])
              .filter((product) => product.type === "debit_card")
              .reduce(
                (sum, product) => sum + parseCents(product.currentBalance),
                0n,
              )
          : parseCents(item.currentBalance);
      totals.set(
        item.currency,
        (totals.get(item.currency) || 0n) + accountBalance,
      );
    }
    return [...totals.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [items, products]);
  const rubleTotal =
    currencyTotals.find(([currency]) => currency === "RUB")?.[1] || 0n;
  const rubleTotalText = formatCents(rubleTotal);
  const foreignTotals = currencyTotals.filter(
    ([currency]) => currency !== "RUB",
  );
  const totalCreditDebt = Object.values(products)
    .flat()
    .reduce((sum, product) => sum + parseCents(product.creditDebt), 0n);
  const cashHistoryPageSize = 20;
  const cashHistoryPageCount = Math.max(
    1,
    Math.ceil(cashMovements.length / cashHistoryPageSize),
  );
  const visibleCashMovements = cashMovements.slice(
    cashHistoryPage * cashHistoryPageSize,
    (cashHistoryPage + 1) * cashHistoryPageSize,
  );
  const accountFormInvalid =
    saving ||
    (bankName.trim() !== "" && !isSupportedBank(bankName)) ||
    (structureType === "foreign" && !isSupportedBank(bankName)) ||
    (structureType === "credit" &&
      (!isSupportedBank(bankName) ||
        !isValidAmount(creditPrincipal) ||
        (creditExisting && !isValidAmount(creditInitialDebt)) ||
        !isValidAmount(creditMonthlyPayment))) ||
    (structureType !== "credit" &&
      structureType !== "ordinary" &&
      !isValidAmount(balance));

  return (
    <div className="pure-page" style={{ padding: 16 }}>
      <PageHeading
        title="Счета"
        subtitle="Банковские счета, продукты и накопления"
      />
      <div className="pure-grid two accounts-summary-grid">
        <Panel title="Общий баланс в рублях" className="accounts-compact-panel">
          <div className="accounts-summary-value">{rubleTotalText}</div>
          <div className="accounts-summary-meta">
            <span>
              {items.filter((item) => item.status === "active").length} активных
              счетов
            </span>
            {foreignTotals.map(([foreignCurrency, amount]) => (
              <span key={foreignCurrency}>
                {formatCents(amount, foreignCurrency)}
              </span>
            ))}
          </div>
          <button
            type="button"
            className="pure-button"
            onClick={() => {
              resetAccountForm();
              setAccountFormOpen(true);
            }}
          >
            <Plus size={14} /> Создать счёт
          </button>
          {totalCreditDebt > 0n && (
            <p
              role="alert"
              style={{ color: "#f87171", fontSize: 11, margin: "9px 0 0" }}
            >
              Задолженность по кредитным картам: {formatCents(totalCreditDebt)}
            </p>
          )}
        </Panel>
        <Panel title="Наличные" className="accounts-compact-panel">
          <div className="compact-summary-lines cash-summary-lines">
            {cashCurrencyOrder
              .filter(
                (code) =>
                  code === "RUB" ||
                  parseCents(cashBalances[code] || "0") !== 0n,
              )
              .map((code) => (
                <div className="compact-summary-line" key={code}>
                  <span>{code}</span>
                  <strong>
                    {formatMoney(cashBalances[code] || "0", code)}
                  </strong>
                </div>
              ))}
          </div>
          <div className="accounts-summary-meta">
            <span>Кошельки наличных по валютам</span>
          </div>
          <div className="accounts-summary-actions">
            <button
              type="button"
              className="pure-button"
              onClick={() => setCashMenuOpen(true)}
            >
              <Plus size={14} /> Снять наличные
            </button>
            <button
              type="button"
              className="pure-button ghost"
              onClick={() => {
                setCashHistoryPage(0);
                setCashHistoryOpen(true);
              }}
            >
              История операций
            </button>
          </div>
        </Panel>
      </div>
      {accountFormOpen && (
        <div
          className="debt-modal-backdrop"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) resetAccountForm();
          }}
        >
          <div
            className="debt-modal accounts-form-modal"
            role="dialog"
            aria-modal="true"
            aria-label={editingAccount ? "Изменить счёт" : "Создать счёт"}
          >
            <div className="debt-modal-heading">
              <div>
                <strong>
                  {editingAccount ? "Изменить счёт" : "Создать счёт"}
                </strong>
                <small>
                  {editingAccount
                    ? "Измените параметры счёта"
                    : "Выберите структуру нового счёта"}
                </small>
              </div>
              <button
                type="button"
                className="pure-button ghost debt-modal-close"
                onClick={resetAccountForm}
              >
                ×
              </button>
            </div>
            <label className="form-label">
              Название
              <input
                className="pure-input"
                value={name}
                maxLength={100}
                onChange={(e) => setName(e.target.value)}
                placeholder="Необязательно"
              />
            </label>
            <label className="form-label" style={{ marginTop: 12 }}>
              Банк
              <div className="bank-picker" ref={bankPickerRef}>
                <div className="bank-picker-control">
                  <input
                    className="pure-input"
                    role="combobox"
                    aria-autocomplete="list"
                    aria-expanded={bankMenuOpen}
                    aria-controls="fluxora-bank-options"
                    autoComplete="off"
                    value={bankMenuOpen ? bankQuery : bankName}
                    maxLength={80}
                    onFocus={() => {
                      setBankQuery(bankName);
                      setBankMenuOpen(true);
                    }}
                    onChange={(event) => {
                      setBankName(event.target.value);
                      setBankQuery(event.target.value);
                      setBankMenuOpen(true);
                    }}
                    placeholder="Найдите или выберите банк"
                  />
                  <button
                    type="button"
                    className="bank-picker-toggle"
                    aria-label="Показать список банков"
                    aria-expanded={bankMenuOpen}
                    onClick={() => {
                      if (!bankMenuOpen) setBankQuery(bankName);
                      setBankMenuOpen((current) => !current);
                    }}
                  >
                    <ChevronDown size={16} />
                  </button>
                </div>
                {bankMenuOpen && (
                  <div
                    className="bank-picker-menu"
                    id="fluxora-bank-options"
                    role="listbox"
                    aria-label="Российские банки"
                  >
                    {filteredBanks.length ? (
                      filteredBanks.map((bank) => (
                        <button
                          type="button"
                          role="option"
                          aria-selected={bankName === bank}
                          className="bank-picker-option"
                          key={bank}
                          onMouseDown={(event) => event.preventDefault()}
                          onClick={() => {
                            setBankName(bank);
                            setBankQuery("");
                            setBankMenuOpen(false);
                          }}
                        >
                          <span>{bank}</span>
                          {bankName === bank && <Check size={15} />}
                        </button>
                      ))
                    ) : (
                      <div className="bank-picker-empty">
                        Банк не найден. Проверьте название.
                      </div>
                    )}
                  </div>
                )}
              </div>
              {((bankName.trim() && !isSupportedBank(bankName)) ||
                (structureType === "foreign" && !bankName.trim())) && (
                <small className="negative">
                  Для иностранного счёта выберите российский банк из списка.
                </small>
              )}
            </label>
            <label className="form-label" style={{ marginTop: 12 }}>
              Тип счёта
              <select
                className="pure-select"
                value={structureType}
                disabled={!!editingAccount}
                onChange={(e) => {
                  const next = e.target.value as StructureType;
                  setStructureType(next);
                  setCurrency(next === "foreign" ? "USD" : "RUB");
                  setBalance("0");
                }}
              >
                <option value="ordinary">Обычный</option>
                <option value="savings">Накопительный</option>
                <option value="foreign">Иностранный</option>
                <option value="credit">Кредитный</option>
              </select>
            </label>
            {structureType === "credit" && (
              <>
                <div style={{ marginTop: 12 }}>
                  <button
                    type="button"
                    className="pure-button ghost"
                    onClick={() => setCreditExisting((value) => !value)}
                  >
                    {creditExisting
                      ? "Оформить новый кредит"
                      : "Уже имеется кредитный продукт"}
                  </button>
                  <small
                    className="muted"
                    style={{ display: "block", marginTop: 6 }}
                  >
                    {creditExisting
                      ? "Внесите фактические параметры действующего кредита."
                      : "Создайте новый кредитный счёт и укажите параметры продукта."}
                  </small>
                </div>
                <div className="pure-grid two" style={{ marginTop: 12 }}>
                  <label className="form-label">
                    Вид кредита
                    <select
                      className="pure-select"
                      value={creditProductType}
                      onChange={(e) => setCreditProductType(e.target.value)}
                    >
                      <option value="cash_loan">Кредит наличными</option>
                      <option value="credit_card">Кредитная карта</option>
                      <option value="refinancing">Рефинансирование</option>
                      <option value="mortgage">Ипотека</option>
                      <option value="auto_loan">Автокредит</option>
                      <option value="education_loan">
                        Образовательный кредит
                      </option>
                      <option value="pos_installment">
                        POS-кредит / рассрочка
                      </option>
                      <option value="secured_real_estate">
                        Кредит под залог недвижимости
                      </option>
                      <option value="overdraft">Овердрафт</option>
                      <option value="microloan">Микрозайм</option>
                    </select>
                  </label>
                  <label className="form-label">
                    Сумма кредита
                    <input
                      className="pure-input"
                      value={creditPrincipal}
                      onChange={(e) => setCreditPrincipal(e.target.value)}
                      inputMode="decimal"
                    />
                  </label>
                  {creditExisting && (
                    <label className="form-label">
                      Задолженность
                      <input
                        className="pure-input"
                        value={creditInitialDebt}
                        onChange={(e) => setCreditInitialDebt(e.target.value)}
                        inputMode="decimal"
                        placeholder="Проценты/Просрочки/Неустойки"
                      />
                    </label>
                  )}
                  <label className="form-label">
                    Ежемесячный платёж
                    <input
                      className="pure-input"
                      value={creditMonthlyPayment}
                      onChange={(e) => setCreditMonthlyPayment(e.target.value)}
                      inputMode="decimal"
                    />
                  </label>
                  <p
                    className="muted accounts-form-full"
                    style={{ fontSize: 12 }}
                  >
                    Для кредита наличными сумма кредита зачисляется в кошелёк
                    наличных.{" "}
                  </p>
                </div>
              </>
            )}
            {structureType === "foreign" && (
              <label className="form-label" style={{ marginTop: 12 }}>
                Валюта
                <select
                  className="pure-select"
                  value={currency}
                  disabled={!!editingAccount}
                  onChange={(e) => setCurrency(e.target.value as Currency)}
                >
                  {currencyOptions
                    .filter((value) => value !== "RUB")
                    .map((value) => (
                      <option key={value} value={value}>
                        {value}
                      </option>
                    ))}
                </select>
              </label>
            )}
            {structureType !== "ordinary" && structureType !== "credit" && (
              <label className="form-label" style={{ marginTop: 12 }}>
                Начальный баланс, {currency}
                <input
                  className="pure-input"
                  inputMode="decimal"
                  value={balance}
                  onChange={(e) => setBalance(e.target.value)}
                  placeholder="0.00"
                />
              </label>
            )}
            {structureType === "ordinary" && (
              <p className="muted" style={{ fontSize: 12, marginTop: 12 }}>
                После создания счёта вы сможете добавить до пяти дебетовых и
                кредитных продуктов.
              </p>
            )}
            <div className="form-row" style={{ marginTop: 14 }}>
              <button
                type="button"
                className="pure-button"
                disabled={accountFormInvalid}
                onClick={() => void saveAccount()}
              >
                {saving
                  ? "Сохранение…"
                  : editingAccount
                    ? "Сохранить изменения"
                    : structureType === "credit"
                      ? "Создать кредитный счёт"
                      : "Создать счёт"}
              </button>
              <button
                type="button"
                className="pure-button ghost"
                onClick={resetAccountForm}
              >
                Отмена
              </button>
            </div>
          </div>
        </div>
      )}
      {cashMenuOpen && (
        <div
          className="debt-modal-backdrop"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setCashMenuOpen(false);
          }}
        >
          <div
            className="debt-modal accounts-form-modal"
            role="dialog"
            aria-modal="true"
            aria-label="Движение наличных"
          >
            <div className="debt-modal-heading">
              <div>
                <strong>Движение наличных</strong>
                <small>Снятие со счёта или внесение наличных</small>
              </div>
              <button
                type="button"
                className="pure-button ghost debt-modal-close"
                onClick={() => setCashMenuOpen(false)}
              >
                ×
              </button>
            </div>
            <div className="pure-grid two">
              <label className="form-label">
                Валюта
                <select
                  className="pure-select"
                  value={cashCurrency}
                  onChange={(e) => {
                    setCashCurrency(e.target.value as Currency);
                    setCashAccountId("");
                    setCashProductId("");
                  }}
                >
                  {currencyOptions.map((value) => (
                    <option key={value} value={value}>
                      {value}
                    </option>
                  ))}
                </select>
              </label>
              <label className="form-label">
                Операция
                <select
                  className="pure-select"
                  value={cashType}
                  onChange={(e) =>
                    setCashType(e.target.value as "withdrawal" | "deposit")
                  }
                >
                  <option value="withdrawal">Снять со счёта</option>
                  <option value="deposit">Внести на счёт</option>
                </select>
              </label>
              <label className="form-label">
                Сумма, {cashCurrency}
                <input
                  className="pure-input"
                  inputMode="decimal"
                  value={cashAmount}
                  onChange={(e) => setCashAmount(e.target.value)}
                  placeholder="0.00"
                />
              </label>
              <label className="form-label">
                Счёт
                <select
                  className="pure-select"
                  value={cashAccountId}
                  onChange={(e) => {
                    const value = e.target.value;
                    setCashAccountId(value);
                    const nextAccount = items.find(
                      (account) => String(account.id) === value,
                    );
                    const debitProduct = (
                      products[nextAccount?.id || 0] || []
                    ).find((product) => product.type === "debit_card");
                    setCashProductId(String(debitProduct?.id || ""));
                  }}
                >
                  {items
                    .filter(
                      (account) =>
                        account.currency === cashCurrency &&
                        account.status === "active" &&
                        (cashCurrency === "RUB"
                          ? account.structureType === "ordinary" &&
                            (products[account.id] || []).some(
                              (product) => product.type === "debit_card",
                            )
                          : account.structureType === "foreign"),
                    )
                    .map((account) => (
                      <option key={account.id} value={account.id}>
                        {account.name}
                      </option>
                    ))}
                </select>
              </label>
              {cashCurrency === "RUB" && (
                <label className="form-label">
                  Дебетовая карта
                  <select
                    className="pure-select"
                    value={cashProductId}
                    onChange={(e) => setCashProductId(e.target.value)}
                  >
                    {(products[Number(cashAccountId)] || [])
                      .filter((product) => product.type === "debit_card")
                      .map((product) => (
                        <option key={product.id} value={product.id}>
                          {product.name}
                        </option>
                      ))}
                  </select>
                </label>
              )}
              <label className="form-label accounts-form-full">
                Название операции
                <input
                  className="pure-input"
                  value={cashTitle}
                  onChange={(e) => setCashTitle(e.target.value)}
                  placeholder={
                    cashType === "withdrawal"
                      ? "Снятие наличных"
                      : "Внесение наличных"
                  }
                />
              </label>
            </div>
            <div className="debt-modal-actions">
              <button
                type="button"
                className="pure-button"
                disabled={
                  saving ||
                  !cashAccountId ||
                  !/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(
                    cashAmount,
                  ) ||
                  Number(cashAmount.replace(",", ".")) <= 0 ||
                  (cashCurrency === "RUB" && !cashProductId)
                }
                onClick={async () => {
                  if (await moveCash()) setCashMenuOpen(false);
                }}
              >
                {saving
                  ? "Сохранение…"
                  : cashType === "withdrawal"
                    ? "Снять наличные"
                    : "Внести наличные"}
              </button>
              <button
                type="button"
                className="pure-button ghost"
                onClick={() => setCashMenuOpen(false)}
              >
                Закрыть
              </button>
            </div>
          </div>
        </div>
      )}
      {cashHistoryOpen && (
        <div
          className="debt-modal-backdrop"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setCashHistoryOpen(false);
          }}
        >
          <div
            className="debt-modal accounts-history-modal"
            role="dialog"
            aria-modal="true"
            aria-label="История операций с наличными"
          >
            <div className="debt-modal-heading">
              <div>
                <strong>История операций с наличными</strong>
                <small>
                  {cashMovements.length} операций · по 20 на странице
                </small>
              </div>
              <button
                type="button"
                className="pure-button ghost debt-modal-close"
                onClick={() => setCashHistoryOpen(false)}
              >
                ×
              </button>
            </div>
            <div className="accounts-history-list">
              {visibleCashMovements.length === 0 ? (
                <div className="empty-note">Операций с наличными пока нет.</div>
              ) : (
                visibleCashMovements.map((movement) => (
                  <div key={movement.id} className="transaction-row">
                    <span className="transaction-icon mint">
                      <WalletCards size={15} />
                    </span>
                    <span className="transaction-copy">
                      <strong>{movement.title}</strong>
                      <small>
                        {movement.date} · ATM ·{" "}
                        {movement.type === "withdrawal"
                          ? "Снятие наличных"
                          : "Пополнение наличных"}
                      </small>
                    </span>
                    <strong className="transaction-amount">
                      {movement.type === "withdrawal" ? "+" : "−"}
                      {formatMoney(movement.amount, movement.currency || "RUB")}
                    </strong>
                  </div>
                ))
              )}
            </div>
            {cashHistoryPageCount > 1 && (
              <div className="accounts-history-pagination">
                <button
                  type="button"
                  className="pure-button ghost"
                  disabled={cashHistoryPage === 0}
                  onClick={() =>
                    setCashHistoryPage((page) => Math.max(0, page - 1))
                  }
                >
                  Назад
                </button>
                <span>
                  Страница {cashHistoryPage + 1} из {cashHistoryPageCount}
                </span>
                <button
                  type="button"
                  className="pure-button ghost"
                  disabled={cashHistoryPage + 1 >= cashHistoryPageCount}
                  onClick={() =>
                    setCashHistoryPage((page) =>
                      Math.min(cashHistoryPageCount - 1, page + 1),
                    )
                  }
                >
                  Далее
                </button>
              </div>
            )}
          </div>
        </div>
      )}
      <div style={{ marginTop: 16 }}>
        <Panel
          title="Мои счета"
          subtitle="Остатки продуктов и отдельных накопительных счетов"
        >
          {loading ? (
            <div className="empty-note">Загружаем счета…</div>
          ) : items.length === 0 ? (
            <div className="empty-note">
              Счетов пока нет. Создайте первый, чтобы начать вести баланс.
            </div>
          ) : (
            <div className="transaction-list">
              {items.map((account) => {
                const accountProducts = products[account.id] || [];
                const productTotal = accountProducts.reduce(
                  (sum, product) => sum + parseCents(product.currentBalance),
                  0n,
                );
                return (
                  <div
                    key={account.id}
                    style={{
                      padding: "14px 0",
                      borderBottom:
                        "1px solid var(--border, rgba(148,163,184,.16))",
                    }}
                  >
                    <div
                      className="transaction-row account-main-row"
                      style={{ border: 0 }}
                    >
                      <span className="transaction-icon mint">
                        <WalletCards size={16} />
                      </span>
                      <span className="transaction-copy">
                        <strong>{account.name}</strong>
                        <small>
                          {[
                            account.bankName,
                            structureLabels[account.structureType],
                            account.currency,
                          ]
                            .filter(Boolean)
                            .join(" · ")}
                        </small>
                      </span>
                      <strong
                        className="transaction-amount"
                        style={{ fontSize: 18 }}
                      >
                        {account.structureType === "ordinary"
                          ? formatCents(productTotal, account.currency)
                          : account.structureType === "credit"
                            ? "−" +
                              formatMoney(
                                account.currentBalance,
                                account.currency,
                              )
                            : formatMoney(
                                account.currentBalance,
                                account.currency,
                              )}
                      </strong>
                      {account.structureType !== "credit" && (
                        <button
                          type="button"
                          className="pure-button ghost"
                          aria-label="Изменить счёт"
                          onClick={() => beginEditAccount(account)}
                        >
                          <Pencil size={14} />
                        </button>
                      )}
                      <button
                        type="button"
                        className="pure-button ghost"
                        aria-label="Удалить счёт вместе с продуктами"
                        onClick={() => setConfirmDeleteAccountId(account.id)}
                      >
                        <Trash2 size={14} />
                      </button>
                    </div>
                    {account.structureType === "credit" && (
                      <div
                        className="credit-account-details"
                        style={{ margin: "8px 0 0 44px" }}
                      >
                        {(() => {
                          const cp = creditProducts.find(
                            (item) => item.accountId === account.id,
                          );
                          const labels: Record<string, string> = {
                            cash_loan: "Кредит наличными",
                            credit_card: "Кредитная карта",
                            refinancing: "Рефинансирование",
                            mortgage: "Ипотека",
                            auto_loan: "Автокредит",
                            education_loan: "Образовательный кредит",
                            pos_installment: "POS-кредит / рассрочка",
                            secured_real_estate:
                              "Кредит под залог недвижимости",
                            overdraft: "Овердрафт",
                            microloan: "Микрозайм",
                          };
                          return cp ? (
                            <>
                              <strong>
                                {labels[cp.productType] || cp.productType}
                              </strong>
                              <small>
                                Ежемесячный платёж:{" "}
                                {formatMoney(cp.monthlyPayment)}
                              </small>
                            </>
                          ) : null;
                        })()}
                      </div>
                    )}
                    {account.structureType === "ordinary" && (
                      <div style={{ margin: "8px 0 0 44px" }}>
                        {accountProducts.map((product) => (
                          <div
                            key={product.id}
                            className="transaction-row account-product-row"
                            style={{ padding: "8px 0" }}
                          >
                            <span className="transaction-icon">
                              <CreditCard size={15} />
                            </span>
                            <span className="transaction-copy">
                              <strong>{product.name}</strong>
                              <small>
                                {product.type === "credit_card"
                                  ? "Кредитная карта"
                                  : "Дебетовая карта"}
                              </small>
                            </span>
                            <span style={{ textAlign: "right" }}>
                              <strong
                                className="transaction-amount"
                                style={{
                                  color:
                                    product.type === "credit_card" &&
                                    Number(product.creditDebt) > 0
                                      ? "#f87171"
                                      : undefined,
                                }}
                              >
                                {formatMoney(product.currentBalance)}
                              </strong>
                              {product.type === "credit_card" && (
                                <small
                                  style={{
                                    display: "block",
                                    color:
                                      Number(product.creditDebt) > 0
                                        ? "#f87171"
                                        : "var(--muted)",
                                  }}
                                >
                                  Задолженность:{" "}
                                  {formatMoney(product.creditDebt)} · Лимит:{" "}
                                  {formatMoney(product.creditLimit)} · Доступно:{" "}
                                  {formatMoney(product.availableCredit)}
                                </small>
                              )}
                              {product.type === "credit_card" &&
                                Number(product.creditDebt) > 0 && (
                                  <button
                                    type="button"
                                    className="pure-button secondary"
                                    style={{ marginTop: 6 }}
                                    onClick={() => beginRepayment(product)}
                                  >
                                    Погасить задолженность
                                  </button>
                                )}
                            </span>
                            <button
                              type="button"
                              className="pure-button ghost"
                              aria-label="Изменить продукт"
                              onClick={() => beginEditProduct(product)}
                            >
                              <Pencil size={14} />
                            </button>
                            <button
                              type="button"
                              className="pure-button ghost"
                              aria-label="Удалить продукт"
                              onClick={() => setConfirmDeleteId(product.id)}
                            >
                              <Trash2 size={14} />
                            </button>
                          </div>
                        ))}
                        {accountProducts.length === 0 && (
                          <p className="muted" style={{ fontSize: 12 }}>
                            В этом счёте пока нет продуктов.
                          </p>
                        )}
                        <button
                          type="button"
                          className="pure-button secondary"
                          style={{ marginTop: 8 }}
                          onClick={() => {
                            resetProductForm();
                            setProductAccountId(account.id);
                          }}
                        >
                          <Plus size={14} /> Добавить продукт (
                          {accountProducts.length}/5)
                        </button>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </Panel>
      </div>
      {repayTarget && (
        <div style={{ marginTop: 16 }}>
          <Panel title="Погашение задолженности" subtitle={repayTarget.name}>
            <div className="pure-grid two">
              <label className="form-label">
                Источник погашения
                <select
                  className="pure-select"
                  value={repaySourceId}
                  onChange={(e) => setRepaySourceId(e.target.value)}
                >
                  {Object.values(products)
                    .flat()
                    .filter(
                      (product) =>
                        product.type === "debit_card" &&
                        product.id !== repayTarget.id &&
                        items.some(
                          (account) =>
                            account.id === product.accountId &&
                            account.currency === "RUB" &&
                            account.status === "active",
                        ),
                    )
                    .map((product) => (
                      <option
                        key={`product:${product.id}`}
                        value={`product:${product.id}`}
                      >
                        {
                          items.find(
                            (account) => account.id === product.accountId,
                          )?.name
                        }{" "}
                        · {product.name} · {formatMoney(product.currentBalance)}
                      </option>
                    ))}
                </select>
              </label>
              <label className="form-label">
                Сумма погашения, ₽
                <input
                  className="pure-input"
                  inputMode="decimal"
                  value={repayAmount}
                  onChange={(e) => setRepayAmount(e.target.value)}
                  placeholder="0.00"
                />
              </label>
            </div>
            <div className="form-row" style={{ marginTop: 12 }}>
              <button
                type="button"
                className="pure-button"
                disabled={
                  saving ||
                  !repaySourceId ||
                  !/^(?:0|[1-9][0-9]{0,17})(?:[.,][0-9]{1,2})?$/.test(
                    repayAmount,
                  ) ||
                  Number(repayAmount.replace(",", ".")) <= 0 ||
                  Number(repayAmount.replace(",", ".")) >
                    Number(repayTarget.creditDebt)
                }
                onClick={() => void submitRepayment()}
              >
                {saving ? "Погашение…" : "Погасить"}
              </button>
              <button
                type="button"
                className="pure-button ghost"
                onClick={() => setRepayTarget(null)}
              >
                Отмена
              </button>
            </div>
          </Panel>
        </div>
      )}
      {productAccountId !== null && (
        <div
          className="debt-modal-backdrop"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) resetProductForm();
          }}
        >
          <div
            className="debt-modal accounts-form-modal"
            role="dialog"
            aria-modal="true"
            aria-label={
              editingProduct ? "Изменить продукт" : "Добавить продукт"
            }
          >
            <div className="debt-modal-heading">
              <div>
                <strong>
                  {editingProduct ? "Изменить продукт" : "Добавить продукт"}
                </strong>
                <small>Добавьте банковский продукт к выбранному счёту</small>
              </div>
              <button
                type="button"
                className="pure-button ghost debt-modal-close"
                onClick={resetProductForm}
              >
                ×
              </button>
            </div>
            <div className="pure-grid two">
              <label className="form-label">
                Название
                <input
                  className="pure-input"
                  value={productName}
                  maxLength={100}
                  onChange={(e) => setProductName(e.target.value)}
                  placeholder="Необязательно"
                />
              </label>
              <label className="form-label">
                Тип продукта
                <select
                  className="pure-select"
                  value={productType}
                  disabled={!!editingProduct}
                  onChange={(e) =>
                    setProductType(e.target.value as Product["type"])
                  }
                >
                  <option value="debit_card">Дебетовая карта</option>
                </select>
                {editingProduct && (
                  <small style={{ color: "var(--muted)" }}>
                    Тип продукта нельзя изменить после создания.
                  </small>
                )}
              </label>
              {productType === "debit_card" ? (
                <label className="form-label">
                  Начальный баланс, ₽
                  <input
                    className="pure-input"
                    value={productBalance}
                    onChange={(e) => setProductBalance(e.target.value)}
                    inputMode="decimal"
                  />
                </label>
              ) : (
                <>
                  <label className="form-label">
                    Кредитный лимит, ₽
                    <input
                      className="pure-input"
                      value={creditLimit}
                      onChange={(e) => setCreditLimit(e.target.value)}
                      inputMode="decimal"
                    />
                  </label>
                  <label className="form-label">
                    Текущая задолженность, ₽
                    <input
                      className="pure-input"
                      value={creditDebt}
                      onChange={(e) => setCreditDebt(e.target.value)}
                      inputMode="decimal"
                    />
                  </label>
                </>
              )}
            </div>
            <div className="form-row" style={{ marginTop: 14 }}>
              <button
                type="button"
                className="pure-button"
                disabled={saving}
                onClick={() => void saveProduct()}
              >
                {saving ? "Сохранение…" : "Сохранить продукт"}
              </button>
              <button
                type="button"
                className="pure-button ghost"
                onClick={resetProductForm}
              >
                Отмена
              </button>
            </div>
          </div>
        </div>
      )}
      {confirmDeleteAccountId !== null && (
        <ConfirmPopover
          title="Удалить счёт вместе с продуктами?"
          message="Счёт и все его продукты будут удалены. История операций и записи о наличных останутся неизменными."
          warning="Все продукты, связанные с этим счётом, также будут удалены."
          actionsClassName="confirm-popover-actions--delete-offset"
          onCancel={() => setConfirmDeleteAccountId(null)}
          onConfirm={() => void deleteAccount(confirmDeleteAccountId)}
        />
      )}
      {confirmDeleteId !== null && (
        <ConfirmPopover
          title="Удалить продукт?"
          message="Продукт будет удалён из списка этого счёта. История операций и записи о наличных останутся неизменными."
          warning="Будет удалён только выбранный продукт. Остальные продукты и счета не изменятся."
          actionsClassName="confirm-popover-actions--delete-offset"
          onCancel={() => setConfirmDeleteId(null)}
          onConfirm={() => void deleteProduct(confirmDeleteId)}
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

export default Accounts;
