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
                // Popover menu bar co theo ideal size, ScrollView ideal ~0 nên mất nội dung: popover cố định cao.
                // ponytail: cao cố định, đo nội dung nếu ít account bị thừa chỗ trống.
                .frame(height: maxHeight.isFinite ? maxHeight : nil)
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
            Logo(size: 36)
            VStack(alignment: .leading, spacing: 2) {
                Text("Howl's AI · Quota").font(.system(size: 17, weight: .semibold)).foregroundStyle(Theme.text)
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
                if store.status[provider]?.capabilities.add == true, store.addingProvider != provider {
                    Button {
                        store.startAdding(provider)
                    } label: {
                        Label("Thêm", systemImage: "plus").font(.system(size: 11, weight: .medium))
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(Theme.accent(provider))
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            if store.addingProvider == provider {
                AddAccountForm(provider: provider).padding(.horizontal, 14).padding(.bottom, 12)
            }
            if let n = store.notice[provider] {
                NoticeLine(text: n.text, isError: n.isError) { store.notice[provider] = nil }
                    .padding(.horizontal, 14).padding(.bottom, 10)
            }
            if let err = store.failure[provider] {
                ErrorLine(text: err).padding(.horizontal, 14).padding(.bottom, 10)
            }
            if let s = store.status[provider] {
                ForEach(Array(s.accounts.enumerated()), id: \.element.id) { i, a in
                    Divider().overlay(Theme.border)
                    AccountRow(provider: provider, account: a, isDefault: a.name == s.default, accent: Theme.accent(provider),
                               mem: s.capabilities.mem == true ? s.memAccount : nil, memPinned: s.memPinned == true,
                               aliases: (s.aliases ?? [:]).filter { $0.value == a.name }.keys.sorted())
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
    let provider: String
    let account: Account
    @EnvironmentObject var store: Store
    let isDefault: Bool
    let accent: Color
    /// mem: account claude-mem đang tóm tắt (nil = provider không hỗ trợ / chưa cài claude-mem).
    let mem: String?
    let memPinned: Bool
    /// aliases: alias tự tạo trỏ tới account này.
    let aliases: [String]
    private var aliasKey: String { "\(provider)/\(account.name)" }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Text(account.name).font(.system(size: 13, weight: .medium)).foregroundStyle(Theme.text)
                if account.type == "api" { Pill(text: "api", color: Theme.muted) }
                Text(account.email).font(.system(size: 11)).foregroundStyle(Theme.muted).lineLimit(1).truncationMode(.middle)
                Spacer(minLength: 8)
                // default: radio, luôn đúng 1 account sáng; bấm account sáng không làm gì.
                ToggleChip(text: "default", on: isDefault, color: accent, help: "Dùng account này khi chạy howl \(provider) không kèm tên") {
                    if !isDefault { Task { await store.setDefault(provider, account.name) } }
                }
                // claude-mem: bật = ghim account này cho claude-mem tóm tắt, tắt = auto (account launch sau cùng).
                if mem != nil, account.type != "api" {
                    let pinned = memPinned && mem == account.name
                    ToggleChip(text: !memPinned && mem == account.name ? "claude-mem · auto" : "claude-mem", on: pinned, color: accent,
                               help: pinned ? "Tắt: claude-mem quay về account launch sau cùng" : "Bật: ghim account này cho claude-mem tóm tắt") {
                        Task { await store.setMem(pinned ? "auto" : account.name) }
                    }
                }
                if let plan = account.quota?.plan, !plan.isEmpty {
                    Text(plan).font(.system(size: 10, weight: .medium)).foregroundStyle(Theme.muted)
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .overlay(Capsule().stroke(Theme.border))
                }
                if account.name != "main" {
                    Button { store.removing = aliasKey } label: { Image(systemName: "trash").font(.system(size: 10)) }
                        .buttonStyle(.plain).foregroundStyle(Theme.muted).disabled(store.busy)
                        .help("Xoá account \(account.name) (thư mục vào Thùng rác)")
                        .confirmationDialog("Xoá account \(account.name)?", isPresented: Binding(get: { store.removing == aliasKey }, set: { if !$0 { store.removing = nil } })) {
                            Button("Xoá", role: .destructive) { Task { await store.removeAccount(provider, account.name) } }
                        } message: {
                            Text("Thư mục account chuyển vào Thùng rác; xoá credential keychain, default và alias trỏ tới account này.")
                        }
                }
            }
            HStack(spacing: 6) {
                ForEach(aliases, id: \.self) { n in
                    HStack(spacing: 3) {
                        Text(n).font(.system(size: 10, weight: .medium).monospaced())
                        Button { Task { await store.removeAlias(provider, n) } } label: { Image(systemName: "xmark").font(.system(size: 8, weight: .bold)) }
                            .buttonStyle(.plain).disabled(store.busy).help("Xoá alias \(n)")
                    }
                    .foregroundStyle(Theme.muted)
                    .padding(.horizontal, 6).padding(.vertical, 2)
                    .overlay(Capsule().stroke(Theme.border))
                }
                // Form inline (không dùng .popover: AccountRow render ở cả Window lẫn MenuBarExtra, popover đôi tự đóng nhau).
                if store.aliasing == aliasKey {
                    TextField("tên alias", text: $store.aliasName).textFieldStyle(.roundedBorder).frame(width: 140)
                        .onSubmit(submitAlias)
                    ToggleChip(text: "Tạo", on: true, color: accent, help: "Tạo alias \(store.aliasName)", action: submitAlias)
                        .disabled(store.aliasName.isEmpty)
                    ToggleChip(text: "Huỷ", on: false, color: accent, help: "Đóng form") { store.aliasing = nil }
                } else {
                    Button { store.aliasName = "\(provider == "gpt" ? "codex" : provider)-"; store.aliasing = aliasKey } label: {
                        Label("alias", systemImage: "plus").font(.system(size: 10, weight: .medium))
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(Theme.muted)
                    .help("Tạo alias zsh chạy account này (ghi ~/.config/howl/aliases.zsh)")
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

/// ToggleChip: nút bật/tắt dạng chip, sáng = bật (nền màu provider), tối = tắt (viền mờ).
struct ToggleChip: View {
    let text: String
    let on: Bool
    let color: Color
    let help: String
    let action: () -> Void
    @EnvironmentObject var store: Store

    var body: some View {
        Button(action: action) {
            Text(text).font(.system(size: 10, weight: .semibold))
                .foregroundStyle(on ? Color.white : Theme.muted)
                .padding(.horizontal, 7).padding(.vertical, 2)
                .background(on ? color : Color.clear, in: Capsule())
                .overlay(Capsule().stroke(on ? color : Theme.border))
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .disabled(store.busy)
        .help(help)
    }
}

extension AccountRow {
    func submitAlias() {
        let n = store.aliasName
        Task { if await store.addAlias(provider, n, account.name) { store.aliasing = nil } }
    }
}

/// Logo: icon app (AppIcon.icns build từ docs/logo.png); chạy ngoài .app thì là icon mặc định.
struct Logo: View {
    var size: CGFloat

    var body: some View {
        Image(nsImage: NSWorkspace.shared.icon(forFile: Bundle.main.bundlePath)).resizable().interpolation(.high).frame(width: size, height: size)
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

/// AddAccountForm: thêm account (hoặc API account với claude) ngay trong thẻ provider.
struct AddAccountForm: View {
    let provider: String
    @EnvironmentObject var store: Store

    private var canAPI: Bool { store.status[provider]?.capabilities.api == true }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if canAPI {
                Picker("", selection: $store.addAPI) {
                    Text("Đăng nhập subscription").tag(false)
                    Text("API key").tag(true)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(maxWidth: 300)
            }
            HStack(spacing: 8) {
                TextField("tên account (chữ, số, _ -)", text: $store.newName)
                    .textFieldStyle(.roundedBorder)
                    .frame(width: 180)
                if store.addAPI && canAPI {
                    SecureField("API key", text: $store.apiKey).textFieldStyle(.roundedBorder)
                }
            }
            if store.addAPI && canAPI {
                TextField("base URL (trống = Anthropic)", text: $store.apiBase).textFieldStyle(.roundedBorder)
            }
            HStack(spacing: 8) {
                Button("Thêm") { Task { await store.submitAdd() } }
                    .keyboardShortcut(.defaultAction)
                    .disabled(store.busy || store.newName.isEmpty || (store.addAPI && store.apiKey.isEmpty))
                Button("Huỷ") { store.addingProvider = nil }
                    .keyboardShortcut(.cancelAction)
                Spacer()
                if !store.addAPI {
                    Text("Sau khi tạo, đăng nhập trong terminal").font(.system(size: 11)).foregroundStyle(Theme.muted)
                }
            }
            .controlSize(.small)
        }
        .font(.system(size: 12))
        .padding(10)
        .background(Theme.bg, in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(Theme.border))
    }
}

/// NoticeLine: kết quả thao tác; lệnh đăng nhập có nút chép.
struct NoticeLine: View {
    let text: String
    let isError: Bool
    let dismiss: () -> Void

    private var command: String? {
        text.range(of: "howl ").map { String(text[$0.lowerBound...]) }
    }

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: isError ? "exclamationmark.circle.fill" : "checkmark.circle.fill")
            Text(text).lineLimit(2).textSelection(.enabled)
            Spacer()
            if let cmd = command, !isError {
                Button("Chép lệnh") {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(cmd, forType: .string)
                }
                .buttonStyle(.plain).fontWeight(.medium)
            }
            Button(action: dismiss) { Image(systemName: "xmark") }.buttonStyle(.plain)
        }
        .font(.system(size: 11))
        .foregroundStyle(isError ? Theme.bad : Theme.ok)
        .padding(.horizontal, 8).padding(.vertical, 6)
        .background((isError ? Theme.bad : Theme.ok).opacity(0.08), in: RoundedRectangle(cornerRadius: 6))
    }
}
