import AppKit
import SwiftUI

struct SettingsView: View {
    @EnvironmentObject var store: Store

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Logo(size: 40)
                VStack(alignment: .leading, spacing: 1) {
                    Text("Howl's AI").font(.system(size: 16, weight: .semibold)).foregroundStyle(Theme.text)
                    Text("Cài đặt provider").font(.system(size: 11)).foregroundStyle(Theme.muted)
                }
                Spacer()
            }
            .padding(.horizontal, 20).padding(.vertical, 12)
            TabView {
                ForEach(store.providers, id: \.self) { p in
                    ProviderSettings(provider: p).tabItem { Text(p) }
                }
            }
        }
        .frame(minWidth: 680, minHeight: 640)
    }
}

struct ProviderSettings: View {
    let provider: String
    @EnvironmentObject var store: Store
    @StateObject private var m = SettingsModel()

    private var status: ProviderStatus? { store.status[provider] }

    var body: some View {
        Form {
            if !m.message.isEmpty {
                Text(m.message).foregroundStyle(m.isError ? .red : .green).textSelection(.enabled)
            }
            Section("Chung") {
                SettingRow(label: "Flags alias", info: "Cờ gắn sau lệnh trong alias \(provider), \(provider)-<account> và alias tự tạo. Mỗi từ bắt đầu bằng -, không chứa ký tự shell. Alias tự tạo cập nhật ngay; alias eval \"$(howl \(provider) alias)\" áp dụng ở shell mới.") {
                    TextField("", text: $m.flags).font(.body.monospaced()).onSubmit(saveFlags)
                    Button("Lưu", action: saveFlags).disabled(m.flags == status?.flags)
                }
                if status?.capabilities.mem == true, let cur = status?.memAccount {
                    SettingRow(label: "claude-mem tóm tắt bằng", info: "Account claude-mem dùng để nén/tóm tắt memory (CLAUDE_MEM_CLAUDE_CONFIG_DIR trong ~/.claude-mem/settings.json). Auto: account vừa launch gần nhất thắng. Ghim: cố định một account, launch account khác không đổi. API account không dùng được vì claude-mem không đọc overlay.") {
                        Picker("", selection: Binding(
                            get: { status?.memPinned == true ? cur : "auto" },
                            set: { sel in act(["claude", "mem", sel], sel == "auto" ? "claude-mem: account launch sau cùng" : "claude-mem tóm tắt bằng \(sel)") }
                        )) {
                            Text("Auto (đang: \(cur))").tag("auto")
                            ForEach((status?.accounts ?? []).filter { $0.type != "api" }) { Text("\($0.name)  \($0.email)").tag($0.name) }
                        }
                        .labelsHidden()
                    }
                }
            }
            if !m.fields.isEmpty {
                Section("Provider config: \(m.configFile?.path ?? "")") {
                    ForEach(m.fields) { f in fieldRow(f) }
                }
            }
            Section {
                DisclosureGroup("Nâng cao: sửa raw") {
                    HStack {
                        Spacer()
                        InfoButton(text: "Toàn bộ file \(m.configFile?.path ?? "") (\(m.configFile?.format ?? "")). Lưu: kiểm cú pháp, backup bản cũ thành .howl-bak-<unix>, ghi qua symlink, giữ mode. File đổi từ lúc tải thì từ chối, bấm Tải lại.")
                    }
                    TextEditor(text: $m.config).font(.body.monospaced()).frame(minHeight: 220)
                    HStack {
                        Button("Tải lại") { Task { await loadConfig() } }
                        Spacer()
                        Button("Lưu") { Task { await saveConfig() } }.disabled(m.configFile == nil || m.config == m.configFile?.content)
                    }
                }
            }
            if status?.capabilities.overlay == true {
                Section("Overlay theo account") {
                    SettingRow(label: "Account", info: "Overlay = setting riêng của một account claude (hcc-settings.json trong thư mục account, 0600), truyền qua --settings, ghi đè settings.json chung. Dùng cho API key, base URL, model riêng. Secret hiện ********, để nguyên thì giữ giá trị cũ.") {
                        Picker("", selection: $m.overlayAccount) {
                            ForEach(status?.accounts ?? []) { Text($0.name).tag($0.name) }
                        }
                        .labelsHidden()
                        .onChange(of: m.overlayAccount) { Task { await loadOverlay() } }
                    }
                    TextEditor(text: $m.overlay).font(.body.monospaced()).frame(minHeight: 140)
                    HStack {
                        Spacer()
                        Button("Lưu overlay") { act(["claude", "overlay", "set", m.overlayAccount], "đã lưu overlay \(m.overlayAccount)", stdin: m.overlay) }
                            .disabled(m.overlayAccount.isEmpty)
                    }
                }
            }
        }
        .formStyle(.grouped)
        .task {
            m.flags = status?.flags ?? ""
            await loadConfig()
            if status?.capabilities.overlay == true, m.overlayAccount.isEmpty { m.overlayAccount = status?.default ?? "main" }
        }
        .onChange(of: status?.flags) { m.flags = status?.flags ?? m.flags }
    }

    /// fieldRow: bool = toggle, enum = picker (có "mặc định" = xoá key), text/number = ô điền + Lưu.
    @ViewBuilder private func fieldRow(_ f: ConfigField) -> some View {
        SettingRow(label: f.label, info: "\(f.info)\n\nKey: \(f.key)") {
            switch f.type {
            case "bool":
                Toggle("", isOn: Binding(get: { f.value == "true" }, set: { put(f, $0 ? "true" : "false") }))
                    .labelsHidden().toggleStyle(.switch)
            case "enum":
                Picker("", selection: Binding(get: { f.value }, set: { put(f, $0) })) {
                    Text("(mặc định)").tag("")
                    ForEach(f.options ?? [], id: \.self) { Text($0).tag($0) }
                    if !f.value.isEmpty, !(f.options ?? []).contains(f.value) { Text(f.value).tag(f.value) }
                }
                .labelsHidden()
            default:
                let draft = Binding(get: { m.drafts[f.key] ?? f.value }, set: { m.drafts[f.key] = $0 })
                TextField(f.value.isEmpty ? "(mặc định)" : "", text: draft)
                    .font(.body.monospaced())
                    .onSubmit { put(f, draft.wrappedValue) }
                Button("Lưu") { put(f, draft.wrappedValue) }.disabled(draft.wrappedValue == f.value)
            }
        }
    }

    private func saveFlags() { act([provider, "flags", m.flags], "đã lưu flags") }

    /// put: ghi một key; rỗng = xoá key (provider dùng mặc định).
    private func put(_ f: ConfigField, _ value: String) {
        Task {
            do {
                _ = try await Howl.run([provider, "config", "put", f.key] + (value.isEmpty ? [] : [value]))
                m.drafts[f.key] = nil
                show("\(f.label): \(value.isEmpty ? "mặc định" : value)", error: false)
            } catch {
                show(error.localizedDescription, error: true)
            }
            await loadConfig()
        }
    }

    private func show(_ text: String, error: Bool) {
        m.message = text
        m.isError = error
    }

    /// act: chạy một lệnh howl, báo kết quả, refresh status.
    private func act(_ args: [String], _ ok: String, stdin: String? = nil, then: @escaping () -> Void = {}) {
        Task {
            do {
                _ = try await Howl.run(args, stdin: stdin)
                show(ok, error: false)
                then()
                await store.refresh()
            } catch {
                show(error.localizedDescription, error: true)
            }
        }
    }

    private func loadConfig() async {
        do {
            let c = try Howl.decode(ConfigFile.self, try await Howl.run([provider, "config", "get"]))
            m.configFile = c
            m.config = c.content
            m.fields = try Howl.decode([ConfigField].self, try await Howl.run([provider, "config", "fields"]))
        } catch {
            show(error.localizedDescription, error: true)
        }
    }

    private func saveConfig() async {
        guard let c = m.configFile else { return }
        do {
            _ = try await Howl.run([provider, "config", "set", "--sha", c.sha256], stdin: m.config)
            show("đã lưu \(c.path) (bản cũ: .howl-bak-*)", error: false)
            await loadConfig()
        } catch {
            show(error.localizedDescription, error: true)
        }
    }

    private func loadOverlay() async {
        guard !m.overlayAccount.isEmpty else { return }
        do {
            m.overlay = try await Howl.run(["claude", "overlay", "get", m.overlayAccount])
        } catch {
            show(error.localizedDescription, error: true)
        }
    }
}

/// SettingsModel: state của một tab (CLT không có macro plugin cho @State nên dùng ObservableObject).
@MainActor
final class SettingsModel: ObservableObject {
    @Published var message = ""
    @Published var isError = false
    @Published var flags = ""
    @Published var config = ""
    @Published var configFile: ConfigFile?
    @Published var overlayAccount = ""
    @Published var overlay = ""
    @Published var fields: [ConfigField] = []
    /// drafts: giá trị đang gõ dở của ô text, theo key.
    @Published var drafts: [String: String] = [:]
}

/// SettingRow: nhãn + nút i + control bên phải.
struct SettingRow<Content: View>: View {
    let label: String
    let info: String
    @ViewBuilder let content: () -> Content

    var body: some View {
        HStack(spacing: 8) {
            Text(label)
            InfoButton(text: info)
            Spacer(minLength: 16)
            content()
        }
    }
}

/// InfoButton: nút i, bấm hiện mô tả setting.
struct InfoButton: View {
    let text: String
    @StateObject private var m = Shown()

    final class Shown: ObservableObject { @Published var on = false }

    var body: some View {
        Button { m.on.toggle() } label: { Image(systemName: "info.circle").foregroundStyle(.secondary) }
            .buttonStyle(.plain)
            .help("Thông tin")
            .popover(isPresented: $m.on, arrowEdge: .bottom) {
                Text(text).font(.callout).textSelection(.enabled)
                    .frame(width: 320, alignment: .leading).fixedSize(horizontal: false, vertical: true).padding(12)
            }
    }
}
