import { useState, type ChangeEvent } from "react";
import { Panel } from "./ui";
import { Download, FileUp, Check, AlertTriangle, Columns3, X, Settings2 } from "lucide-react";

type Product = { id: number; name: string; type: "debit_card" | "credit_card" };
type Account = { id: number; name: string; structureType?: "ordinary" | "savings" | "foreign" | "credit"; products?: Product[] };
type PreviewRow = {
  date: string;
  title: string;
  type: string;
  amount: string;
  category: string;
  accountId: number;
  transferAccountId: number;
  productId: number;
  transferProductId: number;
  transferBankName: string;
  transferExternalAccountKey: string;
  transferAccountName: string;
  transferAccountStructure: string;
  transferCurrency: string;
  transferProductName: string;
  transferProductType: string;
  bankName: string;
  accountName: string;
  accountStructure: string;
  currency: string;
  bankFee: string;
  sourceAmount: string;
  destinationAmount: string;
  exchangeRate: string;
  exchangeSourceRateRUB: string;
  exchangeDestinationRateRUB: string;
  sourceCurrency: string;
  destinationCurrency: string;
  exchangeRateDate: string;
  productName: string;
  productType: string;
  comment: string;
  errors: string[];
};
type Mapping = Record<string, string>;
const tinkoffTypeValue = "__tinkoff_type_from_amount__";
const tinkoffAccountAuto = "__tinkoff_account_auto__";
const tinkoffAccountPrefix = "__tinkoff_account_id__:";
const productPrefix = "__fluxora_product_id__:";
const transferProductPrefix = "__fluxora_transfer_product_id__:";
const fields = [
  { key: "date", label: "Дата", required: true },
  { key: "title", label: "Название", required: true },
  { key: "type", label: "Тип операции", required: true },
  { key: "amount", label: "Сумма", required: true },
  { key: "category", label: "Категория", required: true },
  { key: "accountId", label: "Существующий счёт Fluxora", required: false },
  { key: "productId", label: "Существующий продукт Fluxora", required: false },
  { key: "accountName", label: "Название банковского счёта", required: false },
  { key: "bankName", label: "Банк", required: false },
  { key: "externalAccountKey", label: "Внешний ID счёта", required: false },
  { key: "accountStructure", label: "Тип счёта", required: false },
  { key: "currency", label: "Валюта счёта", required: false },
  { key: "initialBalance", label: "Начальный баланс счёта", required: false },
  { key: "productName", label: "Название продукта", required: false },
  { key: "productType", label: "Тип продукта", required: false },
  { key: "productInitialBalance", label: "Начальный баланс продукта", required: false },
  { key: "creditLimit", label: "Кредитный лимит", required: false },
  { key: "creditDebt", label: "Кредитная задолженность", required: false },
  { key: "transferInitialBalance", label: "Начальный баланс счёта получения", required: false },
  { key: "transferProductInitialBalance", label: "Начальный баланс продукта получения", required: false },
  { key: "transferCreditLimit", label: "Кредитный лимит продукта получения", required: false },
  { key: "transferCreditDebt", label: "Задолженность продукта получения", required: false },
  { key: "cashInitialBalance", label: "Начальный остаток наличных", required: false },
  { key: "bankFee", label: "Комиссия банка (RUB)", required: false },
  { key: "sourceAmount", label: "Исходная сумма обмена", required: false },
  { key: "destinationAmount", label: "Сумма зачисления", required: false },
  { key: "exchangeRate", label: "Эффективный курс обмена", required: false },
  { key: "exchangeSourceRateRUB", label: "Курс исходной валюты к RUB", required: false },
  { key: "exchangeDestinationRateRUB", label: "Курс валюты зачисления к RUB", required: false },
  { key: "sourceCurrency", label: "Исходная валюта", required: false },
  { key: "destinationCurrency", label: "Валюта зачисления", required: false },
  { key: "exchangeRateDate", label: "Дата курса", required: false },
  { key: "transferAccountId", label: "Существующий счёт получения", required: false },
  { key: "transferProductId", label: "Существующий продукт получения", required: false },
  { key: "transferAccountName", label: "Название счёта получения", required: false },
  { key: "transferBankName", label: "Банк получателя", required: false },
  { key: "transferExternalAccountKey", label: "Внешний ID счёта получателя", required: false },
  { key: "transferAccountStructure", label: "Тип счёта получателя", required: false },
  { key: "transferCurrency", label: "Валюта счёта получателя", required: false },
  { key: "transferInitialBalance", label: "Начальный баланс счёта получателя", required: false },
  { key: "transferProductName", label: "Название продукта получателя", required: false },
  { key: "transferProductType", label: "Тип продукта получателя", required: false },
  { key: "transferProductInitialBalance", label: "Начальный баланс продукта получателя", required: false },
  { key: "transferCreditLimit", label: "Кредитный лимит получателя", required: false },
  { key: "transferCreditDebt", label: "Кредитная задолженность получателя", required: false },
  { key: "comment", label: "Комментарий", required: false },
];

export default function CSVTools({
  accounts,
  onImported,
}: {
  accounts: Account[];
  onImported: () => void;
}) {
  const [file, setFile] = useState<File | null>(null);
  const [headers, setHeaders] = useState<string[]>([]);
  const [mapping, setMapping] = useState<Mapping>({});
  const [format, setFormat] = useState("generic");
  const [detectedBank, setDetectedBank] = useState("");
  const [rows, setRows] = useState<PreviewRow[]>([]);
  const [valid, setValid] = useState(0);
  const [invalid, setInvalid] = useState(0);
  const [skipped, setSkipped] = useState(0);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [accountId, setAccountId] = useState("");
  const [category, setCategory] = useState("");
  const [previewed, setPreviewed] = useState(false);
  const [mappingOpen, setMappingOpen] = useState(false);
  const [page, setPage] = useState(0);

  const updatePreviewRow = (index: number, key: keyof PreviewRow, value: string) => {
    setRows((old) => old.map((row, rowIndex) => rowIndex === index
      ? { ...row, [key]: value, ...(key === "amount" && row.type === "exchange" ? { sourceAmount: value } : {}) }
      : row));
    setPreviewed(false);
  };

  const chooseFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const selected = event.target.files?.[0] || null;
    event.target.value = "";
    if (!selected) return;
    setFile(selected);
    setError("");
    setRows([]);
    setPage(0);
    setPreviewed(false);
    setBusy(true);
    try {
      const form = new FormData();
      form.append("file", selected);
      const response = await fetch("/api/import/headers", {
        method: "POST",
        body: form,
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось прочитать заголовки CSV");
      const detectedFormat = data.format || "generic";
      const suggested = { ...(data.suggestedMapping || {}) };
      if (!suggested.accountId && !suggested.accountName && accounts.length === 1) {
        suggested.accountId = String(accounts[0].id);
      }
      setHeaders(data.headers || []);
      setFormat(detectedFormat);
      setDetectedBank(data.bank || "");
      setMapping(suggested);
      const requiredFieldsReady = fields.every((field) => !field.required || Boolean(suggested[field.key]));
      const accountReady = Boolean(suggested.accountId || (suggested.accountName && suggested.currency));
      if (requiredFieldsReady && accountReady) {
        setMappingOpen(false);
        await preview(selected, suggested, false);
      } else {
        setMappingOpen(true);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка чтения файла");
      setFile(null);
      setHeaders([]);
    } finally {
      setBusy(false);
    }
  };

  const preview = async (
    sourceFile: File | null = file,
    sourceMapping: Mapping = mapping,
    preserveRows = true,
  ) => {
    if (!sourceFile) return;
    setBusy(true);
    setError("");
    setPreviewed(false);
    try {
      const form = new FormData();
      form.append("file", sourceFile);
      form.append("mapping", JSON.stringify(sourceMapping));
      if (preserveRows && rows.length > 0) form.append("rows", JSON.stringify(rows));
      const response = await fetch("/api/import/preview", {
        method: "POST",
        body: form,
      });
      const data = await response.json();
      if (!response.ok)
        throw new Error(data.error || "Не удалось проверить CSV");
      setRows(data.rows || []);
      setPage(0);
      setValid(data.valid || 0);
      setInvalid(data.invalid || 0);
      setSkipped(data.skipped || 0);
      setPreviewed(true);
      setMappingOpen(false);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка проверки");
      setRows([]);
    } finally {
      setBusy(false);
    }
  };

  const confirm = async () => {
    if (!file) return;
    setBusy(true);
    setError("");
    try {
      const form = new FormData();
      form.append("file", file);
      form.append("mapping", JSON.stringify(mapping));
      if (rows.length > 0) form.append("rows", JSON.stringify(rows));
      const response = await fetch("/api/import/confirm", {
        method: "POST",
        body: form,
      });
      const data = await response.json();
      if (!response.ok) throw new Error(data.error || "Импорт не выполнен");
      setFile(null);
      setHeaders([]);
      setMapping({});
      setRows([]);
      setPage(0);
      setPreviewed(false);
      setMappingOpen(false);
      onImported();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка импорта");
    } finally {
      setBusy(false);
    }
  };

  const exportURL =
    "/api/export.csv?" +
    new URLSearchParams({ from, to, accountId, category }).toString();
  const mappingReady =
    fields.every((field) => !field.required || Boolean(mapping[field.key])) &&
    Boolean(mapping.accountId || (mapping.accountName && mapping.currency));

  return (
    <Panel
      title="CSV: импорт и экспорт"
      subtitle="Переносите операции между Fluxora и таблицами"
      className="compact-tools-panel csv-compact-panel"
    >
      <div className="pure-grid two csv-columns">
        <div className="csv-column csv-export-column">
          <strong>Экспорт операций</strong>
          <div className="pure-grid two" style={{ marginTop: 10 }}>
            <label className="form-label">
              С даты
              <input
                className="pure-input"
                type="date"
                value={from}
                max={to || undefined}
                onChange={(e) => setFrom(e.target.value)}
              />
            </label>
            <label className="form-label">
              По дату
              <input
                className="pure-input"
                type="date"
                value={to}
                min={from || undefined}
                onChange={(e) => setTo(e.target.value)}
              />
            </label>
            <label className="form-label">
              Счёт
              <select
                className="pure-select"
                value={accountId}
                onChange={(e) => setAccountId(e.target.value)}
              >
                <option value="">Все счета</option>
                {accounts.map((account) => (
                  <option key={account.id} value={account.id}>
                    {account.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="form-label">
              Категория
              <input
                className="pure-input"
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                placeholder="Все категории"
              />
            </label>
          </div>
          <a
            className="pure-button"
            href={exportURL}
            style={{ marginTop: 12, display: "inline-flex" }}
          >
            <Download size={15} />
            Скачать CSV
          </a>
        </div>
        <div className="csv-column csv-import-column">
          <strong>Импорт операций</strong>
          <label
            className="pure-button secondary csv-choose-button"
            style={{ marginTop: 10, cursor: "pointer", display: "inline-flex" }}
          >
            <FileUp size={15} />
            {busy ? "Читаем…" : "Выбрать CSV"}
            <input
              type="file"
              accept=".csv,text/csv"
              hidden
              disabled={busy}
              onChange={chooseFile}
            />
          </label>
          <p
            className="muted csv-import-help"
            style={{ fontSize: 11, marginTop: 8 }}
          >
            До 5 МБ. Fluxora автоматически распознаёт распространённые форматы банковских выписок и сопоставляет колонки. После проверки можно исправить данные строк перед импортом.
          </p>
        </div>
      </div>

      {file && headers.length > 0 && (
        <div className="csv-mapping-summary">
          <div className="csv-mapping-file">
            <Columns3 size={17} />
            <div>
              <strong>{file.name}</strong>
              <small>{detectedBank ? detectedBank + " · формат распознан" : format === "tinkoff" ? "Т-Банк · формат распознан" : "Формат CSV определён по колонкам"}</small>
            </div>
          </div>
          <button className="pure-button secondary" type="button" onClick={() => setMappingOpen(true)}>
            <Settings2 size={15} />
            {mappingOpen ? "Сопоставление открыто" : "Сопоставить колонки"}
          </button>
        </div>
      )}

      {mappingOpen && file && headers.length > 0 && (
        <div
          className="csv-mapping-backdrop"
          role="presentation"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) setMappingOpen(false);
          }}
        >
          <section className="csv-mapping-dialog" role="dialog" aria-modal="true" aria-labelledby="csv-mapping-title">
            <header className="csv-mapping-header">
              <div className="csv-mapping-heading">
                <span className="csv-mapping-icon"><Columns3 size={19} /></span>
                <div>
                  <h3 id="csv-mapping-title">Сопоставление колонок</h3>
                  <p>{file.name}</p>
                </div>
              </div>
              <button className="csv-mapping-close" type="button" aria-label="Закрыть" onClick={() => setMappingOpen(false)}>
                <X size={19} />
              </button>
            </header>
            {format === "tinkoff" && (
              <p className="csv-mapping-hint">
                Формат Tinkoff распознан. Fluxora создаст или найдёт банковский счёт по имени и валюте выписки. Для суммы используется «Сумма в валюте счёта», тип определяется по знаку суммы. Неуспешные операции и строки без учёта в аналитике пропускаются.
              </p>
            )}
            <div className="csv-mapping-fields">
              {fields.map((field) => (
                <label className="form-label" key={field.key}>
                  <span>{field.label}{field.required ? " *" : ""}</span>
                  <select
                    className="pure-select"
                    value={mapping[field.key] || ""}
                    onChange={(event) => {
                      setMapping((old) => ({ ...old, [field.key]: event.target.value }));
                      setRows([]);
                      setPage(0);
                      setPreviewed(false);
                    }}
                  >
                    <option value="">{field.required ? "Выберите колонку" : "Не использовать"}</option>
                    {field.key === "type" && format === "tinkoff" && (
                      <option value={tinkoffTypeValue}>Определять по знаку суммы</option>
                    )}
                    {field.key === "accountId" && format === "tinkoff" && (
                      <option value={tinkoffAccountAuto}>Создать или найти счёт из выписки</option>
                    )}
                    {field.key === "accountId" && accounts.map((account) => (
                      <option key={account.id} value={format === "tinkoff" ? tinkoffAccountPrefix + account.id : String(account.id)}>{account.name}</option>
                    ))}
                    {field.key === "productId" && accounts.flatMap((account) =>
                      (account.products || []).map((product) => (
                        <option key={product.id} value={productPrefix + product.id}>
                          {account.name} · {product.name}{product.type === "credit_card" ? " · кредитная" : " · дебетовая"}
                        </option>
                      )),
                    )}
                    {field.key === "transferProductId" && accounts.flatMap((account) =>
                      (account.products || []).map((product) => (
                        <option key={product.id} value={transferProductPrefix + product.id}>
                          {account.name} · {product.name}
                        </option>
                      )),
                    )}
                    {headers.map((header) => <option key={header} value={header}>{header}</option>)}
                  </select>
                </label>
              ))}
            </div>
            <footer className="csv-mapping-footer">
              <span>{fields.filter((field) => field.required && mapping[field.key]).length} из {fields.filter((field) => field.required).length} обязательных полей заполнено</span>
              <div>
                <button className="pure-button ghost" type="button" onClick={() => setMappingOpen(false)}>Закрыть</button>
                <button
                  className="pure-button"
                  type="button"
                  disabled={busy || !mappingReady}
                  onClick={() => void preview()}
                >
                  {busy ? "Проверка…" : "Проверить файл"}
                </button>
              </div>
            </footer>
          </section>
        </div>
      )}

      {previewed && (
        <div
          className="empty-note"
          style={{
            marginTop: 10,
            display: "flex",
            gap: 12,
            alignItems: "center",
          }}
        >
          <Check size={16} />
          Проверено строк: {rows.length}. Корректных: {valid}. С ошибками:{" "}
          {invalid}.{skipped > 0 ? ` Пропущено по статусу: ${skipped}.` : ""}
        </div>
      )}
      {previewed && invalid === 0 && rows.length > 0 && (
        <button
          className="pure-button"
          disabled={busy}
          style={{ marginTop: 10 }}
          onClick={() => void confirm()}
        >
          <Check size={15} />
          Подтвердить импорт
        </button>
      )}
      {previewed && rows.length > 0 && (
        <div className="transaction-list" style={{ marginTop: 14 }}>
          {rows.slice(page * 12, page * 12 + 12).map((row, pageIndex) => {
            const index = page * 12 + pageIndex;
            return (
              <div className="transaction-row" key={index}>
                <span className={`transaction-icon ${row.errors.length ? "" : "mint"}`}>
                  {row.errors.length ? <AlertTriangle size={15} /> : <Check size={15} />}
                </span>
                <span className="transaction-copy">
                  <small className="muted">{row.type} · {row.accountName || (row.accountId ? "Счёт #" + row.accountId : "Новый счёт")}</small>
                  <div className="pure-grid two" style={{ gap: 8, marginTop: 8 }}>
                    <label className="form-label">
                      Дата
                      <input className="pure-input" value={row.date} onChange={(event) => updatePreviewRow(index, "date", event.target.value)} />
                    </label>
                    <label className="form-label">
                      Название
                      <input className="pure-input" value={row.title} onChange={(event) => updatePreviewRow(index, "title", event.target.value)} />
                    </label>
                    <label className="form-label">
                      Тип операции
                      <select className="pure-select" value={row.type} onChange={(event) => updatePreviewRow(index, "type", event.target.value)}>
                        <option value="income">Доход</option>
                        <option value="expense">Расход</option>
                        <option value="transfer">Перевод</option>
                        <option value="debt_payment">Погашение долга</option>
                        <option value="exchange">Обмен валюты</option>
                        <option value="cash_withdrawal">Снятие наличных</option>
                        <option value="cash_deposit">Внесение наличных</option>
                        <option value="account_snapshot">Снимок счёта</option>
                        <option value="cash_snapshot">Снимок наличных</option>
                      </select>
                    </label>
                    <label className="form-label">
                      Сумма
                      <input className="pure-input" inputMode="decimal" value={row.amount} onChange={(event) => updatePreviewRow(index, "amount", event.target.value)} />
                    </label>
                    <label className="form-label">
                      Категория
                      <input className="pure-input" value={row.category} onChange={(event) => updatePreviewRow(index, "category", event.target.value)} />
                    </label>
                    <label className="form-label">
                      Комиссия, RUB
                      <input className="pure-input" inputMode="decimal" value={row.bankFee || ""} onChange={(event) => updatePreviewRow(index, "bankFee", event.target.value)} />
                    </label>
                    {row.type === "exchange" && (
                      <label className="form-label">
                        Сумма зачисления
                        <input className="pure-input" inputMode="decimal" value={row.destinationAmount || ""} onChange={(event) => updatePreviewRow(index, "destinationAmount", event.target.value)} />
                      </label>
                    )}
                    <label className="form-label">
                      Комментарий
                      <input className="pure-input" value={row.comment || ""} onChange={(event) => updatePreviewRow(index, "comment", event.target.value)} />
                    </label>
                  </div>
                  <small>
                    {row.type === "exchange"
                      ? row.sourceAmount + " " + row.sourceCurrency + " → " + row.destinationAmount + " " + row.destinationCurrency + " · курс " + row.exchangeRate + " от " + row.exchangeRateDate
                      : row.currency || "RUB"}
                    {row.productName ? " · " + row.productName : ""}
                    {(row.type === "transfer" || row.type === "debt_payment" || row.type === "exchange") && row.transferAccountName
                      ? " → " + row.transferAccountName + (row.transferProductName ? " · " + row.transferProductName : "")
                      : ""}
                  </small>
                  {row.errors.length > 0 && (
                    <small style={{ color: "#f87171" }}>{row.errors.join("; ")}</small>
                  )}
                </span>
              </div>
            );
          })}
        </div>
      )}
      {rows.length > 12 && (
        <div className="form-row" style={{ marginTop: 10, justifyContent: "space-between" }}>
          <button className="pure-button secondary" disabled={page === 0} onClick={() => setPage((value) => Math.max(0, value - 1))}>Назад</button>
          <small className="muted">Страница {page + 1} из {Math.ceil(rows.length / 12)}</small>
          <button className="pure-button secondary" disabled={page >= Math.ceil(rows.length / 12) - 1} onClick={() => setPage((value) => Math.min(Math.ceil(rows.length / 12) - 1, value + 1))}>Далее</button>
        </div>
      )}
      {error && (
        <p role="alert" style={{ color: "#f87171", fontSize: 12 }}>
          {error}
        </p>
      )}
    </Panel>
  );
}
