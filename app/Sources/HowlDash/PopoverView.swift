import AppKit
import SwiftUI

struct PopoverView: View {
    var width: CGFloat = 400
    var maxHeight: CGFloat = 560
    @EnvironmentObject var store: Store
    @Environment(\.openSettings) private var openSettings

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    ForEach(store.providers, id: \.self) { ProviderSection(provider: $0) }
                }
                .padding(14)
            }
            .frame(maxHeight: maxHeight)
            Divider()
            HStack {
                Button {
                    Task { await store.refresh() }
                } label: {
                    Label(store.loading ? "Đang tải…" : "Làm mới", systemImage: "arrow.clockwise")
                }
                .disabled(store.loading)
                Spacer()
                Button("Cài đặt…") {
                    NSApp.activate(ignoringOtherApps: true)
                    openSettings()
                }
                Button("Thoát") { NSApp.terminate(nil) }
            }
            .padding(10)
        }
        .frame(minWidth: width, maxWidth: width == 400 ? 400 : .infinity)
    }
}

struct ProviderSection: View {
    let provider: String
    @EnvironmentObject var store: Store

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Text(provider).font(.headline)
                Spacer()
                if store.failure[provider] != nil, let t = store.updated[provider] {
                    Text("cũ từ \(hourMinute.string(from: t))").font(.caption).foregroundStyle(.secondary)
                }
            }
            if let err = store.failure[provider] {
                Text(err).font(.caption).foregroundStyle(.red).lineLimit(3)
            }
            if let s = store.status[provider] {
                ForEach(s.accounts) { AccountRow(account: $0, isDefault: $0.name == s.default) }
            } else if store.failure[provider] == nil {
                ProgressView().controlSize(.small)
            }
        }
    }
}

struct AccountRow: View {
    let account: Account
    let isDefault: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 6) {
                Text(account.name).fontWeight(isDefault ? .semibold : .regular)
                if isDefault { Image(systemName: "star.fill").font(.caption2).foregroundStyle(.yellow).help("account mặc định") }
                Text(account.email).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                Spacer()
                if let plan = account.quota?.plan { Text(plan).font(.caption2).foregroundStyle(.secondary) }
            }
            if let err = account.error {
                Text(err).font(.caption).foregroundStyle(.red).lineLimit(2)
            }
            if let t = account.staleSince {
                Text("số cũ từ \(hourMinute.string(from: t))").font(.caption2).foregroundStyle(.orange)
            }
            if let note = account.quota?.note { Text(note).font(.caption).foregroundStyle(.secondary) }
            ForEach(account.quota?.windows ?? [], id: \.self) { WindowRow(window: $0) }
        }
        .padding(8)
        .background(.quaternary.opacity(0.5), in: RoundedRectangle(cornerRadius: 6))
    }
}

struct WindowRow: View {
    let window: QuotaWindow

    var body: some View {
        HStack(spacing: 8) {
            Text([window.group, window.label].compactMap { $0 }.joined(separator: " · "))
                .font(.caption).frame(width: 150, alignment: .leading).lineLimit(1)
            ProgressView(value: min(max(window.usedPercent, 0), 100), total: 100).tint(usedColor(window.usedPercent))
            Text("\(Int(window.usedPercent.rounded()))%").font(.caption.monospacedDigit()).frame(width: 40, alignment: .trailing)
        }
        .help(window.resetsAt.map { "reset \(resetFormat.string(from: $0))" } ?? "")
        if let r = window.resetsAt {
            Text("reset \(resetFormat.string(from: r))").font(.caption2).foregroundStyle(.secondary)
        }
    }
}
