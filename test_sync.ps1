$ErrorActionPreference = "Stop"
$baseUrl = "http://127.0.0.1:3417"
$currentMonth = "2026-06"

Write-Host "=== 1. Initial reconciliation for $currentMonth ==="
$rec1 = Invoke-RestMethod -Uri "$baseUrl/api/payments/reconciliation?month=$currentMonth" -Method Get
Write-Host "Receivable: $($rec1.totalReceivable)"
Write-Host "Received: $($rec1.totalReceived)"
Write-Host "Outstanding: $($rec1.outstandingBalance)"
Write-Host "Confirmed: $($rec1.confirmedCount), Unconfirmed: $($rec1.unconfirmedCount)"

Write-Host ""
Write-Host "=== 2. Create new order ==="
$equipments = @(
    @{equipmentId="truss-01";quantity=2},
    @{equipmentId="beam-01";quantity=4}
)
$newOrderBody = @{
    clientName="TestClient" + (Get-Random -Minimum 100 -Maximum 999)
    eventName="SyncTest"
    startDate="2026-06-20"
    endDate="2026-06-22"
    deposit=2000
    discount=100
    transportFee=300
    setupFee=500
    lines=$equipments
} | ConvertTo-Json -Depth 3
$newOrder = Invoke-RestMethod -Uri "$baseUrl/api/orders" -Method Post -Body $newOrderBody -ContentType "application/json"
Write-Host "Order created: $($newOrder.id), Payable: $($newOrder.payableAmount)"

Write-Host ""
Write-Host "=== 3. Outbound -> Return -> Settle ==="
Invoke-RestMethod -Uri "$baseUrl/api/orders/$($newOrder.id)/outbound" -Method Post -Body "{}" -ContentType "application/json" | Out-Null
$returnBody = @{lossFee=0;lossDesc=""} | ConvertTo-Json
Invoke-RestMethod -Uri "$baseUrl/api/orders/$($newOrder.id)/return" -Method Post -Body $returnBody -ContentType "application/json" | Out-Null
$settleBody = @{actualDays=2} | ConvertTo-Json
$settledOrder = Invoke-RestMethod -Uri "$baseUrl/api/orders/$($newOrder.id)/settle" -Method Post -Body $settleBody -ContentType "application/json"
Write-Host "Order settled: $($settledOrder.id), PayStatus: $($settledOrder.paymentStatus), Payable: $($settledOrder.payableAmount)"

Write-Host ""
Write-Host "=== 4. Check reconciliation after settlement ==="
$rec2 = Invoke-RestMethod -Uri "$baseUrl/api/payments/reconciliation?month=$currentMonth" -Method Get
Write-Host "Receivable: $($rec2.totalReceivable) (was: $($rec1.totalReceivable))"
Write-Host "Received: $($rec2.totalReceived) (was: $($rec1.totalReceived))"
Write-Host "Outstanding: $($rec2.outstandingBalance) (was: $($rec1.outstandingBalance))"
Write-Host "Confirmed: $($rec2.confirmedCount), Unconfirmed: $($rec2.unconfirmedCount)"
$diffRecv = [decimal]$rec2.totalReceivable - [decimal]$rec1.totalReceivable
$test1Pass = ($diffRecv -eq [decimal]$settledOrder.payableAmount)
$test2Pass = ($rec2.unconfirmedCount -eq $rec1.unconfirmedCount + 1)
$s1 = if ($test1Pass) { "PASS" } else { "FAIL" }
$s2 = if ($test2Pass) { "PASS" } else { "FAIL" }
Write-Host "[$s1] Receivable delta +$diffRecv (expected +$($settledOrder.payableAmount))"
Write-Host "[$s2] Unconfirmed +1 (from $($rec1.unconfirmedCount) to $($rec2.unconfirmedCount))"

Write-Host ""
Write-Host "=== 5. Confirm payment (short 200) ==="
$realReceived = [decimal]$settledOrder.payableAmount - 200
$confirmBody = @{
    orderId=$settledOrder.id
    receivedAmount=$realReceived
    paymentDate="2026-06-21"
    remark="Test short 200"
} | ConvertTo-Json
Invoke-RestMethod -Uri "$baseUrl/api/payments/confirm" -Method Post -Body $confirmBody -ContentType "application/json" | Out-Null
Write-Host "Payment confirmed: Payable $($settledOrder.payableAmount), Received $realReceived"

Write-Host ""
Write-Host "=== 6. Check reconciliation after payment ==="
$rec3 = Invoke-RestMethod -Uri "$baseUrl/api/payments/reconciliation?month=$currentMonth" -Method Get
Write-Host "Receivable: $($rec3.totalReceivable) (was: $($rec2.totalReceivable))"
Write-Host "Received: $($rec3.totalReceived) (was: $($rec2.totalReceived))"
Write-Host "Outstanding: $($rec3.outstandingBalance) (was: $($rec2.outstandingBalance))"
Write-Host "Confirmed: $($rec3.confirmedCount), Unconfirmed: $($rec3.unconfirmedCount), Shortage: $($rec3.shortageCount)"
$diffReceived = [decimal]$rec3.totalReceived - [decimal]$rec2.totalReceived
$test3Pass = ($diffReceived -eq $realReceived)
$test4Pass = ($rec3.confirmedCount -eq $rec2.confirmedCount + 1 -and $rec3.unconfirmedCount -eq $rec2.unconfirmedCount - 1)
$test5Pass = ($rec3.shortageCount -ge 1)
$s3 = if ($test3Pass) { "PASS" } else { "FAIL" }
$s4 = if ($test4Pass) { "PASS" } else { "FAIL" }
$s5 = if ($test5Pass) { "PASS" } else { "FAIL" }
Write-Host "[$s3] Received delta +$diffReceived (expected +$realReceived)"
Write-Host "[$s4] Confirmed +1, Unconfirmed -1"
Write-Host "[$s5] Shortage count > 0"

Write-Host ""
Write-Host "=== Final Result ==="
if ($test1Pass -and $test2Pass -and $test3Pass -and $test4Pass -and $test5Pass) {
    Write-Host "ALL PASS - All sync tests passed!"
} else {
    Write-Host "FAIL - Some tests failed"
}
