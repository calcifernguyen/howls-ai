import AppKit
import SwiftUI

/// PopoverView: khung dashboard (cửa sổ + popover menu bar): header, danh sách provider cuộn được, footer.
struct PopoverView: View {
    var width: CGFloat = 400
    var maxHeight: CGFloat = 560
    @EnvironmentObject var store: Store
    @Environment(\.openSettings) private var openSettings

    var body: some View {
        VStack(spacing: 0) {
            Header()
            ScrollView { DashboardContent().padding(16) }
                .frame(maxHeight: maxHeight)
            Divider().overlay(Theme.border)
            HStack {
                Button("Cài đặt…") {
                    NSApp.activate(ignoringOtherApps: true)
                    openSettings()
                }
                Spacer()
                Button("Thoát") { NSApp.terminate(nil) }
            }
            .buttonStyle(.borderless)
            .foregroundStyle(Theme.muted)
            .font(.system(size: 12))
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
        }
        .frame(minWidth: width, maxWidth: width == 400 ? 400 : .infinity)
        .background(Theme.bg)
        .preferredColorScheme(.light)
    }
}

struct Header: View {
    @EnvironmentObject var store: Store

    var body: some View {
        HStack(alignment: .center, spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text("Quota").font(.system(size: 17, weight: .semibold)).foregroundStyle(Theme.text)
                Text(store.lastRefresh.map { "cập nhật \(hourMinute.string(from: $0))" } ?? "đang tải…")
                    .font(.system(size: 11)).foregroundStyle(Theme.muted)
            }
            Spacer()
            Button {
                Task { await store.refresh() }
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.system(size: 12, weight: .semibold))
                    .rotationEffect(.degrees(store.loading ? 180 : 0))
                    .animation(.easeInOut(duration: 0.4), value: store.loading)
                    .frame(width: 28, height: 28)
                    .background(Theme.card, in: Circle())
                    .overlay(Circle().stroke(Theme.border))
            }
            .buttonStyle(.plain)
            .foregroundStyle(Theme.text)
            .disabled(store.loading)
            .help("Làm mới")
        }
        .padding(.horizontal, 16)
        .padding(.top, 14)
        .padding(.bottom, 12)
        .background(Theme.bg)
    }
}

/// DashboardContent: phần nội dung không cuộn (dùng chung cho snapshot).
struct DashboardContent: View {
    @EnvironmentObject var store: Store

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            ForEach(store.providers, id: \.self) { ProviderCard(provider: $0) }
        }
    }
}

struct ProviderCard: View {
    let provider: String
    @EnvironmentObject var store: Store

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Circle().fill(Theme.accent(provider)).frame(width: 8, height: 8)
                Text(provider).font(.system(size: 13, weight: .semibold)).foregroundStyle(Theme.text)
                if let n = store.status[provider]?.accounts.count {
                    Text("\(n) account").font(.system(size: 11)).foregroundStyle(Theme.muted)
                }
                Spacer()
                if store.failure[provider] != nil, let t = store.updated[provider] {
                    Text("số cũ từ \(hourMinute.string(from: t))").font(.system(size: 11)).foregroundStyle(Theme.warn)
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            if let err = store.failure[provider] {
                ErrorLine(text: err).padding(.horizontal, 14).padding(.bottom, 10)
            }
            if let s = store.status[provider] {
                ForEach(Array(s.accounts.enumerated()), id: \.element.id) { i, a in
                    Divider().overlay(Theme.border)
                    AccountRow(account: a, isDefault: a.name == s.default, accent: Theme.accent(provider))
                }
            } else if store.failure[provider] == nil {
                ProgressView().controlSize(.small).padding(14)
            }
        }
        .background(Theme.card, in: RoundedRectangle(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(Theme.border))
    }
}

struct AccountRow: View {
    let account: Account
    let isDefault: Bool
    let accent: Color

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Text(account.name).font(.system(size: 13, weight: .medium)).foregroundStyle(Theme.text)
                if isDefault { Pill(text: "mặc định", color: accent) }
                if account.type == "api" { Pill(text: "api", color: Theme.muted) }
                Text(account.email).font(.system(size: 11)).foregroundStyle(Theme.muted).lineLimit(1).truncationMode(.middle)
                Spacer(minLength: 8)
                if let plan = account.quota?.plan, !plan.isEmpty {
                    Text(plan).font(.system(size: 10, weight: .medium)).foregroundStyle(Theme.muted)
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .overlay(Capsule().stroke(Theme.border))
                }
            }
            if let err = account.error, account.quota == nil { ErrorLine(text: err) }
            if let t = account.staleSince {
                Text("số cũ từ \(hourMinute.string(from: t)) · \(account.error ?? "")")
                    .font(.system(size: 11)).foregroundStyle(Theme.warn).lineLimit(1)
            }
            if let note = account.quota?.note {
                Text(note).font(.system(size: 11)).foregroundStyle(Theme.muted)
            }
            let windows = account.quota?.windows ?? []
            ForEach(Array(windows.enumerated()), id: \.element) { i, w in
                if let g = w.group, i == 0 || windows[i - 1].group != g {
                    Text(g).font(.system(size: 10, weight: .semibold)).foregroundStyle(Theme.muted)
                        .textCase(.uppercase).padding(.top, i == 0 ? 0 : 2)
                }
                WindowRow(window: w)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }
}

struct Pill: View {
    let text: String
    let color: Color

    var body: some View {
        Text(text).font(.system(size: 10, weight: .semibold)).foregroundStyle(color)
            .padding(.horizontal, 6).padding(.vertical, 2)
            .background(color.opacity(0.12), in: Capsule())
    }
}

struct ErrorLine: View {
    let text: String

    var body: some View {
        HStack(alignment: .top, spacing: 6) {
            Image(systemName: "exclamationmark.circle.fill").font(.system(size: 11))
            Text(text).font(.system(size: 11)).lineLimit(2).textSelection(.enabled)
        }
        .foregroundStyle(Theme.bad)
        .padding(.horizontal, 8).padding(.vertical, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.bad.opacity(0.07), in: RoundedRectangle(cornerRadius: 6))
    }
}

struct QuotaBar: View {
    let used: Double

    var body: some View {
        GeometryReader { g in
            ZStack(alignment: .leading) {
                Capsule().fill(Theme.track)
                Capsule().fill(Theme.level(used)).frame(width: g.size.width * min(max(used, 0), 100) / 100)
            }
        }
        .frame(height: 6)
    }
}

struct WindowRow: View {
    let window: QuotaWindow

    var body: some View {
        HStack(spacing: 10) {
            Text(window.label)
                .font(.system(size: 11)).foregroundStyle(Theme.muted)
                .frame(width: 56, alignment: .leading).lineLimit(1)
            QuotaBar(used: window.usedPercent)
            Text("\(Int(window.usedPercent.rounded()))%")
                .font(.system(size: 11, weight: .semibold).monospacedDigit())
                .foregroundStyle(window.usedPercent >= 80 ? Theme.bad : Theme.text)
                .frame(width: 38, alignment: .trailing)
            Text(window.resetsAt.map { resetFormat.string(from: $0) } ?? "")
                .font(.system(size: 11).monospacedDigit()).foregroundStyle(Theme.muted)
                .frame(width: 64, alignment: .trailing)
        }
        .help(window.resetsAt.map { "reset \(resetFormat.string(from: $0))" } ?? "")
    }
}
