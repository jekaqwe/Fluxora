import { Component, StrictMode, type ErrorInfo, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App.tsx";

class RootErrorBoundary extends Component<
  { children: ReactNode },
  { error: string }
> {
  state = { error: "" };
  static getDerivedStateFromError(error: Error) {
    return { error: error.message || "Неизвестная ошибка интерфейса" };
  }
  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("Fluxora render error:", error, info.componentStack);
  }
  render() {
    if (this.state.error) {
      return (
        <main
          style={{
            minHeight: "100vh",
            display: "grid",
            placeItems: "center",
            padding: 24,
            background: "#101a2b",
            color: "#e7eefc",
            fontFamily: "Arial,sans-serif",
          }}
        >
          <section
            style={{
              width: "min(520px,100%)",
              padding: 28,
              borderRadius: 18,
              background: "#172338",
              border: "1px solid #293953",
            }}
          >
            <h1 style={{ marginTop: 0 }}>Не удалось открыть Fluxora</h1>
            <p style={{ color: "#a9b8d0" }}>
              Произошла ошибка интерфейса. Обновите страницу. Если ошибка
              повторится, передайте этот код поддержке.
            </p>
            <pre
              style={{
                whiteSpace: "pre-wrap",
                overflowWrap: "anywhere",
                color: "#fca5a5",
                fontSize: 12,
              }}
            >
              {this.state.error}
            </pre>
            <button
              onClick={() => window.location.reload()}
              style={{
                padding: "10px 16px",
                border: 0,
                borderRadius: 10,
                background: "#3478f6",
                color: "white",
              }}
            >
              Обновить страницу
            </button>
          </section>
        </main>
      );
    }
    return this.props.children;
  }
}

const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <StrictMode>
      <RootErrorBoundary>
        <App />
      </RootErrorBoundary>
    </StrictMode>,
  );
