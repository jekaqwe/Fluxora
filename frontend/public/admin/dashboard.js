const rows = document.getElementById("report-rows");
const state = document.getElementById("report-state");
const count = document.getElementById("report-count");
const refresh = document.getElementById("refresh");
const logout = document.getElementById("logout");
const esc = (value) =>
  String(value ?? "").replace(
    /[&<>"']/g,
    (ch) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        ch
      ],
  );
async function loadReports() {
  refresh.disabled = true;
  state.hidden = false;
  state.textContent = "Загружаем репорты…";
  rows.innerHTML = "";
  try {
    const session = await fetch("/api/admin/session", {
      credentials: "same-origin",
      cache: "no-store",
    });
    if (!session.ok) {
      location.replace("/");
      return;
    }
    const response = await fetch("/api/admin/reports?limit=50", {
      credentials: "same-origin",
      cache: "no-store",
    });
    const data = await response.json();
    if (!response.ok)
      throw new Error(data.error || "Не удалось загрузить репорты");
    const reports = data.reports || [];
    count.textContent = String(reports.length);
    state.hidden = reports.length > 0;
    if (!reports.length) {
      state.textContent = "Пока нет ни одного репорта.";
      return;
    }
    rows.innerHTML = reports
      .map((item) => {
        const name =
          [item.firstName, item.lastName].filter(Boolean).join(" ") ||
          item.username ||
          "Пользователь";
        const date = new Date(item.createdAt).toLocaleString("ru-RU", {
          dateStyle: "medium",
          timeStyle: "short",
        });
        return (
          '<tr data-ticket-row="' +
          esc(item.ticketNumber) +
          '"><td><strong class="ticket-number">#' +
          esc(item.ticketNumber) +
          '</strong></td><td><span class="category-pill">' +
          esc(item.category) +
          "</span></td><td><strong>" +
          esc(name) +
          '</strong><small class="user-meta">' +
          esc(item.username) +
          " · " +
          esc(item.email) +
          '</small></td><td class="date-cell">' +
          esc(date) +
          '</td><td><div class="ticket-actions"><button class="view-button" data-view-ticket="' +
          esc(item.ticketNumber) +
          '">Просмотреть</button><button class="download-button" data-ticket="' +
          esc(item.ticketNumber) +
          '">ZIP <b>↓</b></button><button class="delete-button" data-delete-ticket="' +
          esc(item.ticketNumber) +
          '">Удалить</button></div></td></tr>'
        );
      })
      .join("");
  } catch (error) {
    state.hidden = false;
    state.textContent =
      error instanceof Error ? error.message : "Ошибка загрузки";
  } finally {
    refresh.disabled = false;
  }
}
async function downloadTicket(ticket, button) {
  button.disabled = true;
  button.textContent = "Готовим архив…";
  try {
    const response = await fetch(
      "/api/admin/reports/" + encodeURIComponent(ticket) + "/download",
      { credentials: "same-origin", cache: "no-store" },
    );
    if (!response.ok) {
      let data = {};
      try {
        data = await response.json();
      } catch {}
      throw new Error(data.error || "Не удалось скачать тикет");
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "fluxora-ticket-" + ticket + ".zip";
    document.body.append(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  } catch (error) {
    state.hidden = false;
    state.textContent =
      error instanceof Error ? error.message : "Ошибка скачивания";
  } finally {
    button.disabled = false;
    button.innerHTML = "Скачать ZIP <b>↓</b>";
  }
}
rows.addEventListener("click", (event) => {
  const view = event.target.closest("[data-view-ticket]");
  if (view) {
    showTicket(view.dataset.viewTicket, view);
    return;
  }
  const remove = event.target.closest("[data-delete-ticket]");
  if (remove) {
    deleteTicket(remove.dataset.deleteTicket, remove);
    return;
  }
  const button = event.target.closest("[data-ticket]");
  if (button) downloadTicket(button.dataset.ticket, button);
});
refresh.addEventListener("click", loadReports);
logout.addEventListener("click", async () => {
  logout.disabled = true;
  try {
    await fetch("/api/admin/logout", {
      method: "POST",
      credentials: "same-origin",
    });
  } finally {
    location.replace("/");
  }
});
loadReports();
const ticketModal = document.getElementById("ticket-modal");
const ticketTitle = document.getElementById("ticket-modal-title");
const ticketBody = document.getElementById("ticket-modal-body");
const ticketClose = document.getElementById("ticket-modal-close");
async function showTicket(ticket, button) {
  button.disabled = true;
  const old = button.textContent;
  button.textContent = "Загружаем…";
  ticketModal.hidden = false;
  document.body.classList.add("modal-open");
  ticketTitle.textContent = "Тикет #" + ticket;
  ticketBody.innerHTML =
    '<div class="report-state">Загружаем содержимое тикета…</div>';
  try {
    const response = await fetch(
      "/api/admin/reports/" + encodeURIComponent(ticket) + "/view",
      { credentials: "same-origin", cache: "no-store" },
    );
    const data = await response.json();
    if (!response.ok) throw new Error(data.error || "Не удалось открыть тикет");
    const attachments = Array.isArray(data.attachments) ? data.attachments : [];
    ticketBody.innerHTML =
      '<pre class="ticket-description">' +
      esc(data.description) +
      "</pre>" +
      (attachments.length
        ? '<div class="ticket-attachments"><h3>Прикреплённые скриншоты</h3><div class="attachment-grid">' +
          attachments
            .map(
              (file) =>
                '<a class="attachment-card" href="' +
                esc(file.url) +
                '" target="_blank" rel="noopener noreferrer"><img src="' +
                esc(file.url) +
                '" alt="' +
                esc(file.name) +
                '" loading="lazy"><span>' +
                esc(file.name) +
                "</span></a>",
            )
            .join("") +
          "</div></div>"
        : '<p class="no-attachments">Вложения отсутствуют</p>');
  } catch (error) {
    ticketBody.innerHTML =
      '<div class="report-state">' +
      esc(error instanceof Error ? error.message : "Ошибка загрузки тикета") +
      "</div>";
  } finally {
    button.disabled = false;
    button.textContent = old;
  }
}
function closeTicketModal() {
  ticketModal.hidden = true;
  ticketBody.innerHTML = "";
  document.body.classList.remove("modal-open");
}
ticketClose.addEventListener("click", closeTicketModal);
ticketModal.addEventListener("click", (event) => {
  if (event.target === ticketModal) closeTicketModal();
});
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && !ticketModal.hidden) closeTicketModal();
});
async function deleteTicket(ticket, button) {
  if (
    !window.confirm(
      "Удалить тикет #" +
        ticket +
        " вместе со всеми прикреплёнными файлами? Это действие нельзя отменить.",
    )
  )
    return;
  button.disabled = true;
  const old = button.textContent;
  button.textContent = "Удаляем…";
  try {
    const response = await fetch(
      "/api/admin/reports/" + encodeURIComponent(ticket) + "/delete",
      { method: "DELETE", credentials: "same-origin", cache: "no-store" },
    );
    let data = {};
    try {
      data = await response.json();
    } catch {}
    if (!response.ok) throw new Error(data.error || "Не удалось удалить тикет");
    const row = button.closest("tr");
    if (row) row.remove();
    count.textContent = String(Math.max(0, Number(count.textContent || 0) - 1));
    if (!rows.querySelector("tr")) {
      state.hidden = false;
      state.textContent = "Пока нет ни одного репорта.";
    }
  } catch (error) {
    state.hidden = false;
    state.textContent =
      error instanceof Error ? error.message : "Ошибка удаления тикета";
    button.disabled = false;
    button.textContent = old;
  }
}
