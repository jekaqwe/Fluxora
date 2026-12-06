import {
  useRef,
  useState,
  type ClipboardEvent,
  type ChangeEvent,
  type FormEvent,
} from "react";
import {
  AlertCircle,
  CheckCircle2,
  FileImage,
  ImagePlus,
  Send,
  X,
} from "lucide-react";
import "./Pure.css";

const categories = [
  "Визуальная неисправность",
  "Техническая неисправность",
  "Другое",
] as const;

const maxImages = 5;
const maxDescriptionLength = 500;
const maxImageSize = 5 * 1024 * 1024;

function Report() {
  const [category, setCategory] = useState<(typeof categories)[number] | "">(
    "",
  );
  const [description, setDescription] = useState("");
  const [attachments, setAttachments] = useState<File[]>([]);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const [ticketNumber, setTicketNumber] = useState("");
  const editorRef = useRef<HTMLDivElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const insertScreenshotMarker = (name: string) => {
    const editor = editorRef.current;
    if (!editor) return;
    editor.focus();
    const selection = window.getSelection();
    if (!selection) return;

    let range: Range;
    if (
      selection.rangeCount > 0 &&
      editor.contains(selection.getRangeAt(0).commonAncestorContainer)
    ) {
      range = selection.getRangeAt(0);
    } else {
      range = document.createRange();
      range.selectNodeContents(editor);
      range.collapse(false);
    }
    const markerLength = Array.from("[Скриншот: " + name + "]").length + 1;
    const nextLength =
      Array.from(editor.innerText).length -
      Array.from(selection.toString()).length +
      markerLength;
    if (nextLength > maxDescriptionLength) {
      setError("Описание слишком длинное. Максимум 500 символов.");
      return;
    }
    range.deleteContents();
    const marker = document.createTextNode(`[Скриншот: ${name}]\n`);
    range.insertNode(marker);
    range.setStartAfter(marker);
    range.collapse(true);
    selection.removeAllRanges();
    selection.addRange(range);
    setDescription(editor.innerText);
  };

  const addImages = (incoming: File[], insertMarkers: boolean) => {
    const accepted: File[] = [];
    const rejected: string[] = [];
    let remaining = Math.max(0, maxImages - attachments.length);

    for (const file of incoming) {
      if (remaining <= 0) {
        rejected.push("Можно прикрепить не более пяти изображений.");
        break;
      }
      if (file.type !== "image/png") {
        rejected.push(
          `«${file.name || "Изображение"}»: поддерживается только PNG.`,
        );
        continue;
      }
      if (file.size <= 0 || file.size > maxImageSize) {
        rejected.push(
          `«${file.name || "Изображение"}»: размер должен быть не более 5 МБ.`,
        );
        continue;
      }
      accepted.push(file);
      remaining -= 1;
    }

    if (accepted.length > 0) {
      setAttachments((current) => [...current, ...accepted]);
      if (insertMarkers) {
        accepted.forEach((_, index) => {
          const number = attachments.length + index + 1;
          insertScreenshotMarker(
            `screenshot-${String(number).padStart(2, "0")}.png`,
          );
        });
      }
    }
    if (rejected.length > 0) setError(rejected.join(" "));
  };

  const handleDescriptionInput = (event: FormEvent<HTMLDivElement>) => {
    const editor = event.currentTarget;
    const value = editor.innerText;
    const characters = Array.from(value);
    if (characters.length > maxDescriptionLength) {
      const truncated = characters.slice(0, maxDescriptionLength).join("");
      editor.innerText = truncated;
      const range = document.createRange();
      range.selectNodeContents(editor);
      range.collapse(false);
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
      setError("Описание слишком длинное. Максимум 500 символов.");
      setDescription(truncated);
      return;
    }
    setDescription(value);
    if (error === "Описание слишком длинное. Максимум 500 символов.")
      setError("");
  };

  const handlePaste = (event: ClipboardEvent<HTMLDivElement>) => {
    const imageItems = Array.from(event.clipboardData.items).filter(
      (item) => item.type === "image/png",
    );
    if (imageItems.length === 0) return;
    event.preventDefault();
    const files = imageItems
      .map((item) => item.getAsFile())
      .filter((file): file is File => file !== null);
    addImages(files, true);
  };

  const handleFileSelection = (event: ChangeEvent<HTMLInputElement>) => {
    addImages(Array.from(event.target.files || []), true);
    event.target.value = "";
  };

  const removeAttachment = (index: number) => {
    let nextDescription = description;
    attachments.forEach((_, oldIndex) => {
      const oldName = `screenshot-${String(oldIndex + 1).padStart(2, "0")}.png`;
      if (oldIndex === index) {
        nextDescription = nextDescription
          .replace(`[Скриншот: ${oldName}]\\n`, "")
          .replace(`[Скриншот: ${oldName}]`, "");
      } else if (oldIndex > index) {
        const newName = `screenshot-${String(oldIndex).padStart(2, "0")}.png`;
        nextDescription = nextDescription.split(oldName).join(newName);
      }
    });
    setDescription(nextDescription);
    if (editorRef.current) editorRef.current.innerText = nextDescription;
    setAttachments((current) =>
      current.filter((_, currentIndex) => currentIndex !== index),
    );
  };

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setError("");
    if (!category) {
      setError("Выберите категорию неисправности.");
      return;
    }
    const currentDescription =
      editorRef.current?.innerText.trim() || description.trim();
    if (!currentDescription) {
      setError("Опишите найденную проблему.");
      return;
    }
    if (Array.from(currentDescription).length > maxDescriptionLength) {
      setError("Описание слишком длинное. Максимум 500 символов.");
      return;
    }

    const formData = new FormData();
    formData.append("category", category);
    formData.append("description", currentDescription);
    attachments.forEach((file, index) => {
      formData.append(
        "screenshots",
        file,
        `screenshot-${String(index + 1).padStart(2, "0")}.png`,
      );
    });

    setSending(true);
    try {
      const response = await fetch("/api/reports", {
        method: "POST",
        body: formData,
      });
      const result = (await response.json().catch(() => ({}))) as {
        error?: string;
        ticketNumber?: string;
      };
      if (!response.ok || !result.ticketNumber) {
        throw new Error(
          result.error || "Не удалось отправить репорт. Попробуйте ещё раз.",
        );
      }
      setTicketNumber(result.ticketNumber);
      setDescription("");
      setAttachments([]);
      if (editorRef.current) editorRef.current.innerText = "";
      setCategory("");
    } catch (submitError) {
      setError(
        submitError instanceof Error
          ? submitError.message
          : "Не удалось отправить репорт.",
      );
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="pure-page report-page" style={{ padding: 16 }}>
      <div className="page-heading">
        <div>
          <h1>Репорты</h1>
          <p>Сообщите о найденной проблеме, чтобы помочь улучшить Fluxora.</p>
        </div>
      </div>

      {ticketNumber && (
        <div className="report-success" role="status">
          <CheckCircle2 size={21} />
          <div>
            <strong>Репорт успешно отправлен</strong>
            <span>Номер тикета: {ticketNumber}</span>
          </div>
          <button
            type="button"
            aria-label="Закрыть уведомление"
            onClick={() => setTicketNumber("")}
          >
            <X size={17} />
          </button>
        </div>
      )}

      <form className="report-form pure-panel" onSubmit={submit}>
        <label className="form-label" htmlFor="report-category">
          Категория неисправности
          <select
            id="report-category"
            className="pure-select"
            value={category}
            onChange={(event) =>
              setCategory(
                event.target.value as (typeof categories)[number] | "",
              )
            }
            disabled={sending}
            required
          >
            <option value="">Выберите категорию</option>
            {categories.map((item) => (
              <option key={item} value={item}>
                {item}
              </option>
            ))}
          </select>
        </label>

        <label className="form-label" htmlFor="report-description">
          Описание проблемы
        </label>
        <div
          id="report-description"
          ref={editorRef}
          className="report-editor"
          contentEditable={!sending}
          role="textbox"
          aria-label="Описание проблемы"
          aria-multiline="true"
          data-placeholder="Опишите, где возникла проблема, что произошло и как её повторить..."
          onInput={handleDescriptionInput}
          onPaste={handlePaste}
          suppressContentEditableWarning
        />
        <div className="report-description-counter" aria-live="polite">
          {Array.from(description).length}/{maxDescriptionLength} символов
        </div>

        <div className="report-attachment-toolbar">
          <div>
            <strong>Скриншоты</strong>
            <span>
              Win + Shift + S, затем Ctrl + V. Также можно выбрать PNG-файлы.
            </span>
          </div>
          <button
            className="pure-button secondary"
            type="button"
            onClick={() => fileInputRef.current?.click()}
            disabled={sending || attachments.length >= maxImages}
          >
            <ImagePlus size={16} />
            Прикрепить
          </button>
          <input
            ref={fileInputRef}
            type="file"
            accept="image/png"
            multiple
            hidden
            onChange={handleFileSelection}
          />
        </div>

        {attachments.length > 0 && (
          <div className="report-attachments">
            {attachments.map((file, index) => (
              <div className="report-attachment" key={`${file.name}-${index}`}>
                <FileImage size={17} />
                <span>screenshot-{String(index + 1).padStart(2, "0")}.png</span>
                <small>{(file.size / 1024).toFixed(0)} КБ</small>
                <button
                  type="button"
                  aria-label="Удалить скриншот"
                  onClick={() => removeAttachment(index)}
                  disabled={sending}
                >
                  <X size={15} />
                </button>
              </div>
            ))}
          </div>
        )}

        {error && (
          <div className="report-error" role="alert">
            <AlertCircle size={16} />
            {error}
          </div>
        )}

        <div className="report-form-footer">
          <span>До пяти PNG-скриншотов, каждый размером до 5 МБ.</span>
          <button
            className="pure-button"
            type="submit"
            disabled={sending || !category || !description.trim()}
          >
            <Send size={15} />
            {sending ? "Отправка..." : "Отправить репорт"}
          </button>
        </div>
      </form>
    </div>
  );
}

export default Report;
