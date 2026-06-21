const state = {
  inventory: [],
  orders: [],
  dashboard: {},
  paymentRecords: [],
  correctionRequests: [],
  selectedOrders: new Set(),
  currentTab: "orders",
  reconciliationData: null,
  batchPaymentData: {},
};

const statusText = {
  reserved: "待出库",
  outbound: "已出库",
  returned: "待结算",
  settled: "已结算",
  canceled: "已取消",
};

const paymentStatusText = {
  unconfirmed: "待收款",
  confirmed: "已收款",
};

const correctionStatusText = {
  pending: "待审批",
  approved: "已通过",
  rejected: "已驳回",
};

const money = new Intl.NumberFormat("zh-CN", { style: "currency", currency: "CNY" });

document.addEventListener("DOMContentLoaded", () => {
  const start = new Date();
  const end = new Date();
  end.setDate(end.getDate() + 2);
  document.querySelector("[name=startDate]").valueAsDate = start;
  document.querySelector("[name=endDate]").valueAsDate = end;

  const currentMonth = new Date().toISOString().slice(0, 7);
  const monthInput = document.getElementById("reconciliationMonth");
  if (monthInput) {
    monthInput.value = currentMonth;
  }

  document.getElementById("refreshBtn").addEventListener("click", loadOverview);
  document.getElementById("statusFilter").addEventListener("change", renderOrders);
  document.getElementById("orderForm").addEventListener("submit", createOrder);

  document.querySelectorAll(".tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.dataset.tab));
  });

  loadOverview();
});

function switchTab(tab) {
  state.currentTab = tab;
  state.selectedOrders.clear();
  state.batchPaymentData = {};

  document.querySelectorAll(".tab-btn").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.tab === tab);
  });

  document.querySelectorAll(".tab-content").forEach((content) => {
    content.classList.toggle("active", content.id === `tab-${tab}`);
  });

  if (tab === "payment") {
    renderPaymentOrders();
  } else if (tab === "reconciliation") {
    loadReconciliation();
  } else if (tab === "corrections") {
    renderCorrections();
  }
}

async function loadOverview() {
  const data = await request("/api/overview");
  state.inventory = data.inventory;
  state.orders = data.orders;
  state.dashboard = data.dashboard;
  state.paymentRecords = data.paymentRecords || [];
  state.correctionRequests = data.correctionRequests || [];
  renderMetrics();
  renderInventoryPicker();
  renderOrders();
  if (state.currentTab === "payment") {
    renderPaymentOrders();
  } else if (state.currentTab === "corrections") {
    renderCorrections();
  } else if (state.currentTab === "reconciliation") {
    await loadReconciliation();
  }
}

function renderMetrics() {
  const metrics = [
    ["进行中订单", state.dashboard.activeOrders || 0],
    ["待结算订单", state.dashboard.toSettle || 0],
    ["应收金额", money.format(state.dashboard.monthlyDue || 0)],
    ["占用押金", money.format(state.dashboard.depositHeld || 0)],
    ["待收款确认", state.dashboard.unconfirmedPaid || 0],
  ];
  document.getElementById("metrics").innerHTML = metrics
    .map(([label, value]) => `
    <article class="metric"><span>${label}</span><strong>${value}</strong></article>
  `)
    .join("");
}

function renderInventoryPicker() {
  document.getElementById("inventoryPicker").innerHTML = state.inventory
    .map((item) => `
    <div class="equip-row">
      <div>
        <strong>${item.name}</strong>
        <small>可用 ${item.available}/${item.stock}，日租 ${money.format(item.dailyRate)}</small>
      </div>
      <input type="number" min="0" max="${item.available}" value="0" data-equipment="${item.id}" aria-label="${item.name} 数量">
    </div>
  `)
    .join("");
}

function renderOrders() {
  const filter = document.getElementById("statusFilter").value;
  const orders = filter ? state.orders.filter((order) => order.status === filter) : state.orders;
  document.getElementById("orders").innerHTML =
    orders
      .map((order) => {
        const items = order.lines
          .map((line) => {
            const equipment = state.inventory.find((item) => item.id === line.equipmentId);
            return `<li>${equipment ? equipment.name : line.equipmentId} × ${line.quantity}</li>`;
          })
          .join("");
        const events = order.events
          .slice(-4)
          .reverse()
          .map((event) => `<li>${event.action}：${event.note}</li>`)
          .join("");

        const paymentBadge = getPaymentBadge(order);
        const orderClass = getOrderClass(order);

        return `
      <article class="order ${orderClass}">
        <div class="order-head">
          <div>
            <h3>${order.id} · ${order.clientName}</h3>
            <p>${order.eventName}｜${order.startDate} 至 ${order.endDate}</p>
          </div>
          <div class="status-group">
            <span class="status">${statusText[order.status] || order.status}</span>
            ${paymentBadge}
          </div>
        </div>
        <div class="summary">
          <div><span>应收</span><strong>${money.format(order.payableAmount)}</strong></div>
          <div><span>押金</span><strong>${money.format(order.deposit)}</strong></div>
          <div><span>损耗</span><strong>${money.format(order.damageFee)}</strong></div>
          <div><span>退还</span><strong>${money.format(order.refundAmount)}</strong></div>
        </div>
        ${order.paymentStatus === "confirmed" ? renderPaymentInfo(order) : ""}
        <ul class="items">${items}</ul>
        <ul class="events">${events}</ul>
        <div class="actions">${renderActions(order)}</div>
      </article>
    `;
      })
      .join("") || `<p>没有符合条件的订单。</p>`;
}

function getPaymentBadge(order) {
  if (order.status !== "settled") return "";
  if (order.paymentStatus === "confirmed") {
    const diff = order.receivedAmount - order.payableAmount;
    const diffClass = diff < 0 ? "payment-shortage" : "payment-ok";
    return `<span class="payment-badge confirmed ${diffClass}">
      ${paymentStatusText[order.paymentStatus]}
      ${diff !== 0 ? `（差额 ${money.format(diff)}）` : ""}
    </span>`;
  }
  return `<span class="payment-badge unconfirmed">${paymentStatusText[order.paymentStatus]}</span>`;
}

function getOrderClass(order) {
  if (order.status === "settled" && order.paymentStatus === "unconfirmed") {
    return "order-unconfirmed-payment";
  }
  if (order.paymentStatus === "confirmed") {
    const diff = order.receivedAmount - order.payableAmount;
    if (diff < 0) return "order-shortage";
  }
  return "";
}

function renderPaymentInfo(order) {
  const diff = order.receivedAmount - order.payableAmount;
  const diffClass = diff < 0 ? "amount-negative" : "";
  return `
    <div class="payment-info">
      <div><span>实收金额</span><strong>${money.format(order.receivedAmount)}</strong></div>
      <div><span>收款日期</span><strong>${order.paymentDate || "-"}</strong></div>
      <div><span>差额</span><strong class="${diffClass}">${money.format(diff)}</strong></div>
      ${order.paymentRemark ? `<div><span>备注</span><strong>${order.paymentRemark}</strong></div>` : ""}
    </div>
  `;
}

function renderActions(order) {
  const actions = [];
  if (order.status === "reserved") {
    actions.push(`<button class="secondary" onclick="outbound('${order.id}')">确认出库</button>`);
    actions.push(`<button class="danger" onclick="cancelOrder('${order.id}')">取消订单</button>`);
  }
  if (order.status === "outbound") {
    actions.push(`<button class="secondary" onclick="returnOrder('${order.id}')">登记归还</button>`);
    actions.push(`<button class="danger" onclick="cancelOrder('${order.id}')">取消并回滚库存</button>`);
  }
  if (order.status === "returned") {
    actions.push(`<button class="primary" onclick="settleOrder('${order.id}')">完成结算</button>`);
  }
  if (order.status === "settled") {
    if (order.paymentStatus === "unconfirmed") {
      actions.push(`<button class="primary" onclick="openPaymentModal('${order.id}')">确认收款</button>`);
    } else {
      actions.push(`<button class="secondary" onclick="openCorrectionModal('${order.id}')">申请修正</button>`);
    }
  }
  return actions.join("");
}

function renderPaymentOrders() {
  const settledOrders = state.orders.filter((o) => o.status === "settled");
  const container = document.getElementById("paymentOrders");
  const batchActions = document.getElementById("batchActions");

  const hasSelected = state.selectedOrders.size > 0;
  batchActions.style.display = hasSelected ? "flex" : "none";

  if (settledOrders.length === 0) {
    container.innerHTML = `<p>暂无已结算订单。</p>`;
    return;
  }

  container.innerHTML = settledOrders
    .map((order) => {
      const items = order.lines
        .map((line) => {
          const equipment = state.inventory.find((item) => item.id === line.equipmentId);
          return `<li>${equipment ? equipment.name : line.equipmentId} × ${line.quantity}</li>`;
        })
        .join("");

      const isSelected = state.selectedOrders.has(order.id);
      const isConfirmed = order.paymentStatus === "confirmed";
      const diff = order.receivedAmount - order.payableAmount;
      const diffClass = diff < 0 ? "amount-negative" : "";
      const orderClass = isConfirmed
        ? diff < 0
          ? "order-shortage"
          : ""
        : "order-unconfirmed-payment";

      const batchInput = !isConfirmed
        ? `<div class="batch-payment-input">
             <label>实收金额：
               <input type="number" min="0" step="1" 
                 data-order="${order.id}" 
                 value="${state.batchPaymentData[order.id] || ""}" 
                 placeholder="请输入实收金额"
                 onchange="updateBatchPayment('${order.id}', this.value)"
                 ${!isSelected ? "disabled" : ""}>
             </label>
             <label>收款日期：
               <input type="date" 
                 data-date="${order.id}"
                 value="${new Date().toISOString().slice(0, 10)}"
                 ${!isSelected ? "disabled" : ""}>
             </label>
           </div>`
        : "";

      return `
      <article class="order ${orderClass}">
        <div class="order-head">
          <div style="display:flex;align-items:center;gap:12px;">
            ${!isConfirmed ? `<input type="checkbox" class="order-checkbox" 
              data-id="${order.id}" 
              ${isSelected ? "checked" : ""}
              onchange="toggleSelectOrder('${order.id}', this.checked)">` : ""}
            <div>
              <h3>${order.id} · ${order.clientName}</h3>
              <p>${order.eventName}｜${order.startDate} 至 ${order.endDate}</p>
            </div>
          </div>
          <div class="status-group">
            <span class="status">${statusText[order.status]}</span>
            <span class="payment-badge ${order.paymentStatus} ${diff < 0 ? "payment-shortage" : ""}">
              ${paymentStatusText[order.paymentStatus]}
              ${isConfirmed && diff !== 0 ? `（差额 ${money.format(diff)}）` : ""}
            </span>
          </div>
        </div>
        <div class="summary">
          <div><span>应收</span><strong>${money.format(order.payableAmount)}</strong></div>
          ${isConfirmed ? `<div><span>实收</span><strong>${money.format(order.receivedAmount)}</strong></div>` : ""}
          ${isConfirmed ? `<div><span>差额</span><strong class="${diffClass}">${money.format(diff)}</strong></div>` : ""}
          ${isConfirmed ? `<div><span>收款日期</span><strong>${order.paymentDate}</strong></div>` : ""}
          ${!isConfirmed ? `<div><span>押金</span><strong>${money.format(order.deposit)}</strong></div>` : ""}
          ${!isConfirmed ? `<div><span>退还</span><strong>${money.format(order.refundAmount)}</strong></div>` : ""}
        </div>
        ${batchInput}
        <ul class="items">${items}</ul>
        <div class="actions">
          ${!isConfirmed ? `<button class="primary" onclick="openPaymentModal('${order.id}')">单独确认收款</button>` : `<button class="secondary" onclick="openCorrectionModal('${order.id}')">申请修正</button>`}
        </div>
      </article>
    `;
    })
    .join("");
}

function toggleSelectOrder(orderId, checked) {
  if (checked) {
    state.selectedOrders.add(orderId);
  } else {
    state.selectedOrders.delete(orderId);
    delete state.batchPaymentData[orderId];
  }
  renderPaymentOrders();
}

function updateBatchPayment(orderId, value) {
  state.batchPaymentData[orderId] = parseFloat(value) || 0;
}

async function confirmBatch() {
  const items = [];
  const errors = [];

  state.selectedOrders.forEach((orderId) => {
    const amount = state.batchPaymentData[orderId];
    const dateInput = document.querySelector(`[data-date="${orderId}"]`);
    const paymentDate = dateInput ? dateInput.value : new Date().toISOString().slice(0, 10);

    if (!amount || amount <= 0) {
      errors.push(`订单 ${orderId} 未填写实收金额`);
    } else {
      items.push({
        orderId,
        receivedAmount: amount,
        paymentDate,
        remark: "批量确认收款",
      });
    }
  });

  if (errors.length > 0) {
    toast("以下订单存在问题：\n" + errors.join("\n"));
    return;
  }

  if (items.length === 0) {
    toast("请先选择订单并填写实收金额");
    return;
  }

  const confirmed = confirm(`确定要批量确认 ${items.length} 笔收款吗？`);
  if (!confirmed) return;

  try {
    const result = await request("/api/payments/batch-confirm", {
      method: "POST",
      body: JSON.stringify({ items }),
    });

    if (result.success) {
      toast(result.message);
      state.selectedOrders.clear();
      state.batchPaymentData = {};
      loadOverview();
    } else {
      toast("批量确认失败：\n" + (result.errors || []).join("\n"));
    }
  } catch (e) {
    toast("批量确认失败：" + e.message);
  }
}

function cancelBatch() {
  state.selectedOrders.clear();
  state.batchPaymentData = {};
  renderPaymentOrders();
}

async function loadReconciliation() {
  const month = document.getElementById("reconciliationMonth").value;
  if (!month) return;

  try {
    const data = await request(`/api/payments/reconciliation?month=${month}`);
    state.reconciliationData = data;
    renderReconciliation();
  } catch (e) {
    toast("加载对账数据失败：" + e.message);
  }
}

function renderReconciliation() {
  const data = state.reconciliationData;
  if (!data) {
    document.getElementById("reconciliationSummary").innerHTML = "";
    document.getElementById("reconciliationOrders").innerHTML = "";
    return;
  }

  const summaryEl = document.getElementById("reconciliationSummary");
  const ordersEl = document.getElementById("reconciliationOrders");

  summaryEl.innerHTML = `
    <div class="reconciliation-metrics">
      <div class="reconciliation-metric">
        <span>月份</span>
        <strong>${data.month}</strong>
      </div>
      <div class="reconciliation-metric">
        <span>应收合计</span>
        <strong class="amount-receivable">${money.format(data.totalReceivable)}</strong>
      </div>
      <div class="reconciliation-metric">
        <span>实收合计</span>
        <strong class="amount-received">${money.format(data.totalReceived)}</strong>
      </div>
      <div class="reconciliation-metric">
        <span>未结差额</span>
        <strong class="${data.outstandingBalance > 0 ? "amount-negative" : ""}">${money.format(data.outstandingBalance)}</strong>
      </div>
      <div class="reconciliation-metric">
        <span>已确认收款</span>
        <strong>${data.confirmedCount} 笔</strong>
      </div>
      <div class="reconciliation-metric">
        <span>待确认收款</span>
        <strong class="unconfirmed-count">${data.unconfirmedCount} 笔</strong>
      </div>
      <div class="reconciliation-metric">
        <span>实收不足</span>
        <strong class="${data.shortageCount > 0 ? "amount-negative" : ""}">${data.shortageCount} 笔</strong>
      </div>
    </div>
  `;

  if (!data.orders || data.orders.length === 0) {
    ordersEl.innerHTML = `<p>该月份暂无已结算订单。</p>`;
    return;
  }

  ordersEl.innerHTML = data.orders
    .map((order) => {
      const isConfirmed = order.paymentStatus === "confirmed";
      const diff = isConfirmed ? order.receivedAmount - order.payableAmount : -order.payableAmount;
      const diffClass = diff < 0 ? "amount-negative" : "";
      const orderClass = isConfirmed
        ? diff < 0
          ? "order-shortage"
          : ""
        : "order-unconfirmed-payment";

      return `
      <article class="order ${orderClass}">
        <div class="order-head">
          <div>
            <h3>${order.id} · ${order.clientName}</h3>
            <p>${order.eventName}｜${order.startDate} 至 ${order.endDate}</p>
          </div>
          <div class="status-group">
            <span class="payment-badge ${order.paymentStatus} ${diff < 0 ? "payment-shortage" : ""}">
              ${paymentStatusText[order.paymentStatus]}
            </span>
          </div>
        </div>
        <div class="summary">
          <div><span>应收</span><strong>${money.format(order.payableAmount)}</strong></div>
          <div><span>实收</span><strong>${isConfirmed ? money.format(order.receivedAmount) : "-"}</strong></div>
          <div><span>差额</span><strong class="${diffClass}">${isConfirmed ? money.format(diff) : money.format(-order.payableAmount)}</strong></div>
          ${isConfirmed ? `<div><span>收款日期</span><strong>${order.paymentDate}</strong></div>` : ""}
        </div>
      </article>
    `;
    })
    .join("");
}

function renderCorrections() {
  const container = document.getElementById("correctionList");
  const corrections = state.correctionRequests || [];

  if (corrections.length === 0) {
    container.innerHTML = `<p>暂无修正申请。</p>`;
    return;
  }

  const pendingCorrections = corrections.filter((c) => c.status === "pending");
  const processedCorrections = corrections.filter((c) => c.status !== "pending");
  const sorted = [...pendingCorrections, ...processedCorrections];

  container.innerHTML = sorted
    .map((corr) => {
      const order = state.orders.find((o) => o.id === corr.orderId);
      const isPending = corr.status === "pending";
      const diff = corr.newReceived - corr.originalReceived;
      const diffClass = diff < 0 ? "amount-negative" : "";

      return `
      <article class="order ${isPending ? "order-pending-correction" : ""}">
        <div class="order-head">
          <div>
            <h3>${corr.id} · 订单 ${corr.orderId}</h3>
            <p>${order ? `${order.clientName} - ${order.eventName}` : ""}</p>
          </div>
          <span class="payment-badge ${corr.status}">${correctionStatusText[corr.status]}</span>
        </div>
        <div class="summary">
          <div><span>原实收</span><strong>${money.format(corr.originalReceived)}</strong></div>
          <div><span>申请修正为</span><strong>${money.format(corr.newReceived)}</strong></div>
          <div><span>变动</span><strong class="${diffClass}">${money.format(diff)}</strong></div>
          <div><span>申请时间</span><strong>${corr.createdAt.slice(0, 10)}</strong></div>
        </div>
        <div class="correction-reason">
          <strong>修正原因：</strong>
          <p>${corr.reason}</p>
        </div>
        ${
          isPending
            ? `<div class="actions">
              <button class="primary" onclick="approveCorrection('${corr.id}')">通过</button>
              <button class="danger" onclick="rejectCorrection('${corr.id}')">驳回</button>
            </div>`
            : corr.approvedAt
            ? `<div class="correction-approved">处理时间：${corr.approvedAt.slice(0, 10)}</div>`
            : ""
        }
      </article>
    `;
    })
    .join("");
}

function openModal(title, bodyContent, onConfirm) {
  document.getElementById("modalTitle").textContent = title;
  document.getElementById("modalBody").innerHTML = bodyContent;
  document.getElementById("modal").hidden = false;

  const confirmBtn = document.getElementById("modalConfirm");
  confirmBtn.onclick = onConfirm;
}

function closeModal() {
  document.getElementById("modal").hidden = true;
  document.getElementById("modalBody").innerHTML = "";
}

function openPaymentModal(orderId) {
  const order = state.orders.find((o) => o.id === orderId);
  if (!order) return;

  const diff = order.payableAmount;

  const body = `
    <div class="payment-form">
      <div class="form-row">
        <label>订单编号</label>
        <strong>${order.id} · ${order.clientName}</strong>
      </div>
      <div class="form-row">
        <label>应收金额</label>
        <strong class="amount-receivable">${money.format(order.payableAmount)}</strong>
      </div>
      <div class="form-row">
        <label>实收金额 <span class="required">*</span></label>
        <input type="number" id="paymentAmount" min="0" step="1" value="${order.payableAmount}" placeholder="请输入实收金额">
      </div>
      <div class="form-row">
        <label>收款日期 <span class="required">*</span></label>
        <input type="date" id="paymentDate" value="${new Date().toISOString().slice(0, 10)}">
      </div>
      <div class="form-row">
        <label>预估差额</label>
        <strong id="paymentDiff" class="${diff < 0 ? "amount-negative" : ""}">${money.format(0)}</strong>
      </div>
      <div class="form-row">
        <label>备注</label>
        <textarea id="paymentRemark" rows="2" placeholder="可选"></textarea>
      </div>
    </div>
  `;

  openModal("收款确认", body, async () => {
    const amount = parseFloat(document.getElementById("paymentAmount").value);
    const paymentDate = document.getElementById("paymentDate").value;
    const remark = document.getElementById("paymentRemark").value;

    if (!amount || amount < 0) {
      toast("请输入有效的实收金额");
      return;
    }

    try {
      await request("/api/payments/confirm", {
        method: "POST",
        body: JSON.stringify({
          orderId,
          receivedAmount: amount,
          paymentDate,
          remark,
        }),
      });
      toast("收款确认成功");
      closeModal();
      loadOverview();
    } catch (e) {
      toast("收款确认失败：" + e.message);
    }
  });

  setTimeout(() => {
    const amountInput = document.getElementById("paymentAmount");
    const diffEl = document.getElementById("paymentDiff");
    amountInput.addEventListener("input", () => {
      const val = parseFloat(amountInput.value) || 0;
      const diff = val - order.payableAmount;
      diffEl.textContent = money.format(diff);
      diffEl.className = diff < 0 ? "amount-negative" : "";
    });
  }, 50);
}

function openCorrectionModal(orderId) {
  const order = state.orders.find((o) => o.id === orderId);
  if (!order) return;

  const body = `
    <div class="payment-form">
      <div class="form-row">
        <label>订单编号</label>
        <strong>${order.id} · ${order.clientName}</strong>
      </div>
      <div class="form-row">
        <label>当前实收</label>
        <strong>${money.format(order.receivedAmount)}</strong>
      </div>
      <div class="form-row">
        <label>应收金额</label>
        <strong>${money.format(order.payableAmount)}</strong>
      </div>
      <div class="form-row">
        <label>修正后实收 <span class="required">*</span></label>
        <input type="number" id="correctionAmount" min="0" step="1" value="${order.receivedAmount}" placeholder="请输入修正后的实收金额">
      </div>
      <div class="form-row">
        <label>修正原因 <span class="required">*</span></label>
        <textarea id="correctionReason" rows="3" placeholder="请详细说明修正原因"></textarea>
      </div>
      <div class="warning-box">
        <strong>注意：</strong>收款确认后不允许直接修改，提交修正申请后需审批通过才能生效。
      </div>
    </div>
  `;

  openModal("申请修正实收金额", body, async () => {
    const newReceived = parseFloat(document.getElementById("correctionAmount").value);
    const reason = document.getElementById("correctionReason").value.trim();

    if (!newReceived || newReceived < 0) {
      toast("请输入有效的实收金额");
      return;
    }
    if (!reason) {
      toast("请填写修正原因");
      return;
    }

    try {
      await request("/api/corrections", {
        method: "POST",
        body: JSON.stringify({
          orderId,
          newReceived,
          reason,
        }),
      });
      toast("修正申请已提交，等待审批");
      closeModal();
      loadOverview();
    } catch (e) {
      toast("提交失败：" + e.message);
    }
  });
}

async function approveCorrection(correctionId) {
  const note = prompt("审批备注", "同意修正");
  if (note === null) return;

  try {
    await request(`/api/corrections/${correctionId}/approve`, {
      method: "POST",
      body: JSON.stringify({
        approved: true,
        note: note || "",
      }),
    });
    toast("修正申请已通过");
    loadOverview();
  } catch (e) {
    toast("审批失败：" + e.message);
  }
}

async function rejectCorrection(correctionId) {
  const note = prompt("驳回原因", "");
  if (note === null) return;
  if (!note.trim()) {
    toast("请填写驳回原因");
    return;
  }

  try {
    await request(`/api/corrections/${correctionId}/reject`, {
      method: "POST",
      body: JSON.stringify({
        approved: false,
        note,
      }),
    });
    toast("修正申请已驳回");
    loadOverview();
  } catch (e) {
    toast("审批失败：" + e.message);
  }
}

async function createOrder(event) {
  event.preventDefault();
  const form = new FormData(event.currentTarget);
  const lines = [...document.querySelectorAll("[data-equipment]")]
    .map((input) => ({ equipmentId: input.dataset.equipment, quantity: Number(input.value) }))
    .filter((line) => line.quantity > 0);
  await request("/api/orders", {
    method: "POST",
    body: JSON.stringify({
      clientName: form.get("clientName"),
      eventName: form.get("eventName"),
      startDate: form.get("startDate"),
      endDate: form.get("endDate"),
      deposit: Number(form.get("deposit")),
      transportFee: Number(form.get("transportFee")),
      setupFee: Number(form.get("setupFee")),
      discount: Number(form.get("discount")),
      lines,
    }),
  });
  toast("订单已创建，刷新后仍会保留。");
  event.currentTarget.reset();
  loadOverview();
}

async function outbound(id) {
  await request(`/api/orders/${id}/outbound`, { method: "POST" });
  toast("已出库，库存已扣减。");
  loadOverview();
}

async function returnOrder(id) {
  const order = state.orders.find((item) => item.id === id);
  const damaged = [];
  for (const line of order.lines) {
    const equipment = state.inventory.find((item) => item.id === line.equipmentId);
    const value = prompt(`${equipment ? equipment.name : line.equipmentId} 损坏数量，订单数量 ${line.quantity}`, "0");
    const quantity = Number(value || 0);
    if (quantity > 0) damaged.push({ equipmentId: line.equipmentId, quantity });
  }
  const actualReturn = prompt("实际归还日期，晚于结束日期会产生逾期费", new Date().toISOString().slice(0, 10));
  await request(`/api/orders/${id}/return`, {
    method: "POST",
    body: JSON.stringify({ damagedItems: damaged, actualReturn, note: "前端登记归还" }),
  });
  toast("归还已登记，库存已恢复并重算损耗/逾期。");
  loadOverview();
}

async function settleOrder(id) {
  const note = prompt("结算备注", "财务确认应收和押金退还");
  await request(`/api/orders/${id}/settle`, { method: "POST", body: JSON.stringify({ note }) });
  toast("订单已结算。");
  loadOverview();
}

async function cancelOrder(id) {
  const fee = Number(prompt("取消费，不能超过押金", "300") || 0);
  const reason = prompt("取消原因", "客户调整活动计划");
  await request(`/api/orders/${id}/cancel`, { method: "POST", body: JSON.stringify({ fee, reason }) });
  toast("订单已取消，已出库订单会恢复库存。");
  loadOverview();
}

async function request(url, options = {}) {
  const response = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await response.json();
  if (!response.ok) {
    toast(data.error || "请求失败");
    throw new Error(data.error || "request failed");
  }
  return data;
}

function toast(message) {
  const box = document.getElementById("toast");
  box.textContent = message;
  box.hidden = false;
  clearTimeout(window.toastTimer);
  window.toastTimer = setTimeout(() => {
    box.hidden = true;
  }, 2600);
}
