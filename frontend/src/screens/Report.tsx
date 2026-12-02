import { useEffect, useState } from "react";
import CSVTools from "./CSVTools";

type Product = { id: number; name: string; type: "debit_card" | "credit_card" };
type Account = { id: number; name: string; structureType?: "ordinary" | "savings" | "foreign" | "credit"; products?: Product[] };

function Report() {
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [loading, setLoading] = useState(true);

  const load = async () => {
    try {
      const response = await fetch("/api/accounts");
      if (!response.ok) throw new Error("Не удалось загрузить счета");
      const rawAccounts = await response.json() as Account[];
      const loaded = await Promise.all(rawAccounts.map(async (account) => {
        if (account.structureType !== "ordinary") return { ...account, products: [] };
        const productsResponse = await fetch("/api/products?accountId=" + account.id);
        if (!productsResponse.ok) throw new Error("Не удалось загрузить продукты счетов");
        return { ...account, products: await productsResponse.json() as Product[] };
      }));
      setAccounts(loaded);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { void load(); }, []);

  if (loading) return <div className="empty-note">Загружаем данные отчёта…</div>;
  return <div className="pure-page" style={{ padding: 16 }}><h1>Репорт</h1><p className="muted">Импорт и экспорт финансовых данных Fluxora</p><CSVTools accounts={accounts} onImported={() => void load()} /></div>;
}

export default Report;
