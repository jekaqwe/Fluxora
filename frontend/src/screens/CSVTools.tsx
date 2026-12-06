import { DatePicker } from "./ui";
import { useState, type ChangeEvent } from "react";
import { Panel } from "./ui";
import {
  Download,
  FileUp,
  CheckCircle2,
  AlertTriangle,
  LoaderCircle,
} from "lucide-react";

type Product = { id: number; name: string; type: "debit_card" | "credit_card" };
type Account = {
  id: number;
  name: string;
  structureType?: "ordinary" | "savings" | "foreign" | "credit";
  products?: Product[];
};
type Mapping = Record<string, string>;

const DEFAULT_PRODUCT = "__default_product_name__";
const DEFAULT_DEBIT_TYPE = "__default_debit_type__";

export default function CSVTools({
  accounts,
  onImported,
}: {
  accounts: Account[];
  onImported: () => void;
}) {
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [accountId, setAccountId] = useState("");
  const [category, setCategory] = useState("");
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState(0);
  const [stage, setStage] = useState("Подготовка файла…");
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");

  const importFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0] || null;
    event.target.value = "";
    if (!file) return;
    if (!file.name.toLowerCase().endsWith(".csv") && file.type !== "text/csv") {
      setError("Выберите файл CSV.");
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      setError("Размер CSV-файла не должен превышать 5 МБ.");
      return;
    }

    setBusy(true);
    setProgress(8);
    setError("");
    setSuccess("");
    try {
      const headersForm = new FormData();
      headersForm.append("file", file);
      setStage("Читаем и распознаём банковскую выписку…");
      const headersResponse = await fetch("/api/import/headers", {
        method: "POST",
        body: headersForm,
      });
      const headersData = await headersResponse.json();
      if (!headersResponse.ok)
        throw new Error(headersData.error || "Не удалось распознать CSV-файл.");
      const mapping: Mapping = { ...(headersData.suggestedMapping || {}) };

      // When the statement has no account metadata, safely use the only available account.
      if (!mapping.accountId && !mapping.accountName && accounts.length === 1) {
        const account = accounts[0];
        mapping.accountId = String(account.id);
        if (account.structureType === "ordinary") {
          if (!mapping.productId && account.products?.length)
            mapping.productId = String(account.products[0].id);
          if (!mapping.productId && !mapping.productName) {
            mapping.productName = DEFAULT_PRODUCT;
            mapping.productType = DEFAULT_DEBIT_TYPE;
          }
        }
      }
      setProgress(32);

      setStage("Проверяем операции и счета…");
      const previewForm = new FormData();
      previewForm.append("file", file);
      previewForm.append("mapping", JSON.stringify(mapping));
      const previewResponse = await fetch("/api/import/preview", {
        method: "POST",
        body: previewForm,
      });
      const previewData = await previewResponse.json();
      if (!previewResponse.ok)
        throw new Error(
          previewData.error || "Не удалось проверить операции из файла.",
        );
      const rows = Array.isArray(previewData.rows) ? previewData.rows : [];
      const invalid = Number(previewData.invalid || 0);
      if (rows.length === 0)
        throw new Error("В файле не найдено операций для импорта.");
      if (invalid > 0 || Number(previewData.valid || 0) !== rows.length) {
        const firstError = rows.find(
          (row: { errors?: string[] }) => row.errors?.length,
        )?.errors?.[0];
        throw new Error(
          firstError
            ? `Не удалось автоматически обработать выписку: ${firstError}`
            : `Проверка не пройдена: ${invalid} строк с ошибками.`,
        );
      }
      setProgress(68);

      setStage("Импортируем операции в Fluxora…");
      const confirmForm = new FormData();
      confirmForm.append("file", file);
      confirmForm.append("mapping", JSON.stringify(mapping));
      const confirmResponse = await fetch("/api/import/confirm", {
        method: "POST",
        body: confirmForm,
      });
      const confirmData = await confirmResponse.json();
      if (!confirmResponse.ok)
        throw new Error(confirmData.error || "Не удалось завершить импорт.");
      setProgress(100);
      setStage("Импорт завершён");
      setSuccess(
        `Импортировано операций: ${confirmData.imported ?? rows.length}.`,
      );
      onImported();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось импортировать CSV-файл.",
      );
    } finally {
      setBusy(false);
    }
  };

  const exportURL =
    "/api/export.csv?" +
    new URLSearchParams({ from, to, accountId, category }).toString();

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
              <DatePicker
                value={from}
                max={to || undefined}
                onChange={setFrom}
              />
            </label>
            <label className="form-label">
              По дату
              <DatePicker value={to} min={from || undefined} onChange={setTo} />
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
            style={{
              marginTop: 10,
              cursor: busy ? "wait" : "pointer",
              display: "inline-flex",
              opacity: busy ? 0.6 : 1,
            }}
          >
            <FileUp size={15} />
            {busy ? "Импортируем…" : "Выбрать CSV"}
            <input
              type="file"
              accept=".csv,text/csv"
              hidden
              disabled={busy}
              onChange={importFile}
            />
          </label>
          <p
            className="muted csv-import-help"
            style={{ fontSize: 11, marginTop: 8 }}
          >
            До 5 МБ. Распознавание, проверка и импорт выполняются автоматически.
          </p>
        </div>
      </div>

      {(busy || error || success) && (
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="csv-import-status-title"
          style={{
            position: "fixed",
            inset: 0,
            zIndex: 1000,
            display: "grid",
            placeItems: "center",
            padding: 18,
            background: "rgba(5, 12, 25, .66)",
            backdropFilter: "blur(8px)",
          }}
        >
          <section
            style={{
              width: "min(420px, 100%)",
              padding: 24,
              borderRadius: 20,
              background: "var(--pure-surface, #172338)",
              border: "1px solid var(--pure-line, #293953)",
              boxShadow: "0 24px 80px rgba(0,0,0,.35)",
              color: "var(--pure-ink, #e7eefc)",
            }}
          >
            <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
              {busy ? (
                <LoaderCircle size={23} className="animate-spin" />
              ) : error ? (
                <AlertTriangle size={23} color="#f59e0b" />
              ) : (
                <CheckCircle2 size={23} color="#22c55e" />
              )}
              <strong id="csv-import-status-title">
                {busy
                  ? "Импорт CSV"
                  : error
                    ? "Не удалось импортировать файл"
                    : "Импорт завершён"}
              </strong>
            </div>
            <p
              style={{
                margin: "16px 0",
                color: "var(--pure-muted, #9aabc6)",
                fontSize: 13,
              }}
            >
              {busy ? stage : error || success}
            </p>
            {busy && (
              <div
                style={{
                  height: 7,
                  overflow: "hidden",
                  borderRadius: 99,
                  background: "var(--pure-line, #293953)",
                }}
              >
                <div
                  style={{
                    height: "100%",
                    width: progress + "%",
                    borderRadius: 99,
                    background: "linear-gradient(90deg,#3478f6,#8b5cf6)",
                    transition: "width .25s ease",
                  }}
                />
              </div>
            )}
            {!busy && (
              <button
                className="pure-button"
                style={{ marginTop: 4 }}
                onClick={() => {
                  setError("");
                  setSuccess("");
                  setProgress(0);
                }}
              >
                Закрыть
              </button>
            )}
          </section>
        </div>
      )}
    </Panel>
  );
}
