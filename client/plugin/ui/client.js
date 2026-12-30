window.__ModuleLoader__.load({
  id: 'onepanel-dsh-managed',
  factory(require) {
    const { createElement: h, useState, useEffect } = require('react')
    const endpoint = '__ONEPANEL_BRIDGE__'
    const labels = {
      initializing: '正在核验账号',
      switching: '正在同步企业配置',
      ready: '已同步',
      offline: '离线使用',
      repair: '需要重新同步',
      occupied: '配置文件被占用',
      modified: '配置文件已变化',
      no_space: '磁盘空间不足',
      io_error: '配置文件无法读取',
      revoked_config: '正在核对授权',
    }
    const messages = {
      client_incompatible: '当前验证版仅支持 1.x 扩展，请检查客户端版本',
      invalid_server: '请使用 HTTPS 服务端根地址',
      unsupported_bundle: '此版本暂不支持该插件包',
      artifact_mismatch: '安装包校验失败',
      name_conflict: '名称与现有资源冲突',
      invalid_choice: '请刷新后重试',
      busy: '正在处理上一项操作',
      credential_failed: '凭据写入失败',
    }
    const inputStyle = {
      display: 'block',
      height: 38,
      width: '100%',
      boxSizing: 'border-box',
      padding: '0 11px',
      border: '1px solid #ced5df',
      borderRadius: 8,
      background: '#fff',
      color: '#192331',
      fontSize: 14,
    }
    const row = { display: 'flex', gap: 10, alignItems: 'center', flexWrap: 'wrap' }
    const overlay = {
      position: 'fixed',
      inset: 0,
      zIndex: 100000,
      pointerEvents: 'auto',
      display: 'grid',
      placeItems: 'center',
      background: '#f3f6fa',
      color: '#172238',
      fontSize: 14,
    }
    const card = {
      width: 'min(410px,94vw)',
      boxSizing: 'border-box',
      padding: '30px 34px',
      background: '#fff',
      borderRadius: 18,
      boxShadow: '0 12px 44px #142c4e0b',
      border: '1px solid #e1e7ef',
    }
    function button(text, fn, primary = false, disabled = false) {
      return h(
        'button',
        {
          type: fn ? 'button' : 'submit',
          disabled,
          onClick: fn,
          style: {
            height: 34,
            borderRadius: 7,
            border: '1px solid ' + (primary ? '#275df2' : '#d4dce7'),
            background: primary ? '#275df2' : '#fff',
            padding: '0 15px',
            color: primary ? '#fff' : '#23314a',
            opacity: disabled ? 0.5 : 1,
            cursor: 'pointer',
          },
        },
        text,
      )
    }
    async function rpc(op, data) {
      const r = await fetch(endpoint, {
        method: 'POST',
        cache: 'no-store',
        credentials: 'omit',
        body: JSON.stringify({ op, data }),
      })
      const out = await r.json()
      if (!r.ok)
        throw new Error(
          out.status === 401
            ? '账号或密码不正确'
            : messages[out.error] || '操作失败，请检查服务端地址和连接状态',
        )
      return out
    }
    function useClient() {
      const [view, set] = useState({ status: 'initializing' })
      const [error, fail] = useState('')
      useEffect(() => {
        let alive = true
        const poll = () =>
          rpc('state')
            .then((v) => {
              if (alive) set(v)
            })
            .catch(() => {
              if (alive) set({ status: 'unavailable' })
            })
        poll()
        const timer = setInterval(poll, 800)
        return () => {
          alive = false
          clearInterval(timer)
        }
      }, [])
      const run = async (op, data) => {
        fail('')
        try {
          set(await rpc(op, data))
        } catch (e) {
          fail(e.message)
        }
      }
      return {
        view,
        run,
        error: error && h('div', { role: 'alert', style: { color: '#c33434', margin: '10px 0' } }, error),
      }
    }
    function Login() {
      const { view: v, run, error } = useClient()
      if (['ready', 'offline'].includes(v.status)) return null
      const setup = v.status === 'setup'
      const login = ['login', 'closed'].includes(v.status)
      const form = login || setup
      const field = (label, name, type = 'text', value = '') =>
        h(
          'label',
          { style: { display: 'grid', gap: 6, marginBottom: 15 } },
          label,
          h('input', {
            name,
            type,
            style: inputStyle,
            defaultValue: value,
            autoComplete: type === 'password' ? 'off' : 'on',
            required: true,
          }),
        )
      const submit = (e) => {
        e.preventDefault()
        const data = Object.fromEntries(new FormData(e.currentTarget))
        if (form) run(setup ? 'setup' : 'login', data)
      }
      const wait = ['initializing', 'switching'].includes(v.status)
      return h(
        'div',
        { style: overlay, 'data-testid': 'enterprise-overlay' },
        h(
          'form',
          { key: setup ? 'setup' : login ? 'login' : 'block', onSubmit: submit, style: card },
          h('strong', { style: { color: '#1659f5', fontSize: 18 } }, '1Panel DSH'),
          h(
            'h2',
            { style: { fontSize: 21, fontWeight: 600, margin: '18px 0' } },
            login ? '登录企业账号' : setup ? '设置新密码' : wait ? labels[v.status] : '企业功能已停用',
          ),
          setup &&
            h(
              'p',
              { style: { lineHeight: 1.6, marginBottom: 14 } },
              '请设置至少 8 位、含英文字母和数字的新密码。',
              v.expiresAt && '临时凭据有效期至 ' + new Date(v.expiresAt).toLocaleString(),
              v.remaining != null && '，剩余可用 ' + v.remaining + ' 次。',
            ),
          login && field('服务端地址', 'address', 'url', v.address),
          login && field('登录账号', 'loginName'),
          form && field(setup ? '新密码' : '密码', 'password', 'password'),
          setup && field('确认密码', 'confirm', 'password'),
          login &&
            h(
              'label',
              { style: { ...row, marginBottom: 15, gap: 7 } },
              h('input', { name: 'remember', type: 'checkbox' }),
              '记住我',
            ),
          !form &&
            !wait &&
            h(
              'p',
              { style: { lineHeight: 1.7, marginBottom: 18 } },
              v.status === 'occupied'
                ? '企业配置文件被占用。请关闭占用程序，联网重新同步成功后才能恢复。'
                : v.status === 'unavailable'
                  ? '正在连接客户端后台服务…'
                  : (labels[v.status] || '同步失败') + '。请检查连接后重新同步。',
            ),
          error,
          form
            ? h(
                'div',
                { style: { ...row, justifyContent: 'flex-end' } },
                setup && button('返回', () => run('logout')),
                button(setup ? '保存' : '登录', null, true, v.busy),
              )
            : !wait &&
                v.status !== 'unavailable' &&
                h(
                  'div',
                  { style: row },
                  button('退出登录', () => run('logout')),
                  button('重新同步', () => run('sync'), true, v.busy),
                ),
        ),
      )
    }
    function Settings() {
      const { view: v, run, error } = useClient()
      return h(
        'section',
        { style: { padding: 20, fontSize: 14 } },
        h('h2', { style: { fontSize: 18, fontWeight: 600, marginBottom: 16 } }, '企业设置'),
        h('p', null, v.account, ' · ', v.address),
        h(
          'div',
          { style: { ...row, margin: '16px 0' } },
          h('span', null, labels[v.status]),
          button('重新同步', () => run('sync'), true, v.busy),
          button('退出登录', () => run('logout')),
        ),
        error,
        h('p', null, '企业模型　', v.models?.join('、') || '暂无'),
      )
    }
    // DSH's editable settings rows only cover locally configured providers.
    // Render dynamic registrations through the extension slot in the same panel.
    function ManagedModels() {
      const { view } = useClient()
      if (!view.providers?.length) return null
      const border = '1px solid color-mix(in srgb, currentColor 12%, transparent)'
      const muted = { fontSize: 12, opacity: 0.65 }
      return h(
        'section',
        { 'aria-label': '企业模型', style: { marginTop: 24, overflowWrap: 'anywhere' } },
        h('h3', { style: { fontSize: 16, fontWeight: 600, margin: 0 } }, '企业模型'),
        h(
          'p',
          { style: { margin: '6px 0 14px', fontSize: 13, opacity: 0.65 } },
          '由服务端统一配置，在对话中选择即可使用。',
        ),
        ...view.providers.map((provider) =>
          h(
            'section',
            { key: provider.id, style: { border, borderRadius: 16, padding: '0 16px', marginBottom: 12 } },
            h(
              'div',
              { style: { ...row, justifyContent: 'space-between', minHeight: 46 } },
              h('strong', { style: { fontSize: 14, fontWeight: 500 } }, provider.name),
              h('span', { style: muted }, '只读'),
            ),
            ...provider.models.map((model) =>
              h(
                'div',
                { key: model.id, style: { ...row, borderTop: border, padding: '11px 0', fontSize: 14 } },
                h('span', null, model.name),
                model.id !== model.name && h('span', { style: muted }, model.id),
              ),
            ),
          ),
        ),
      )
    }
    function Catalog() {
      const { view: v, run, error } = useClient()
      return h(
        'section',
        {
          'aria-label': '企业扩展',
          style: {
            width: '100%',
            height: '100%',
            boxSizing: 'border-box',
            overflowY: 'auto',
            overflowWrap: 'anywhere',
            padding: '44px clamp(16px, 5%, 48px)',
            fontSize: 14,
          },
        },
        h('h1', { style: { fontSize: 20, fontWeight: 600, margin: '0 0 18px' } }, '企业扩展'),
        error,
        v.status === 'offline' && h('p', { role: 'status' }, '当前离线，重新连接服务端后可管理扩展。'),
        v.items?.length === 0 && h('p', { role: 'status', style: { opacity: 0.65 } }, '暂无企业扩展'),
        ...(v.items ?? []).map((x) => {
          const op = (label, action) =>
            button(label, () => run('choose', { id: x.id, action }), false, v.busy || v.status !== 'ready')
          return h(
            'section',
            {
              key: x.id,
              'aria-label': x.name,
              style: {
                borderBottom: '1px solid color-mix(in srgb, currentColor 12%, transparent)',
                padding: '16px 0',
              },
            },
            h(
              'div',
              { style: row },
              h('strong', null, x.name),
              h(
                'span',
                { style: { opacity: 0.7 } },
                { plugin: '插件', connector: '连接器', skill: '技能' }[x.kind] + ' · ' + x.version,
              ),
              h('span', { style: { flex: 1 } }),
              !x.choice
                ? op('安装', 'install')
                : h(
                    'div',
                    { style: row },
                    x.outdated && op('升级', 'update'),
                    x.choice.enabled ? op('禁用', 'disable') : op('启用', 'enable'),
                    op('卸载', 'remove'),
                  ),
            ),
            x.outdated &&
              h(
                'p',
                { style: { marginTop: 10 } },
                '本机版本 ' + x.choice.version + ' 已暂停使用，升级后可继续使用。',
              ),
            x.waiting && h('p', { style: { marginTop: 10 } }, '请填写个人凭据。'),
            x.range && x.range !== '1.x' && h('p', null, '要求客户端版本 ' + x.range),
            x.choice?.enabled &&
              !x.outdated &&
              x.oauth &&
              !x.waiting &&
              (x.authorizationUrl
                ? h(
                    'a',
                    {
                      href: x.authorizationUrl,
                      target: '_blank',
                      rel: 'noreferrer noopener',
                      style: { color: '#275df2' },
                    },
                    '在浏览器中授权',
                  )
                : button('授权', () => run('authorize', { id: x.id }), false, v.busy)),
            x.choice &&
              !x.outdated &&
              x.fields.map((field) =>
                h(
                  'form',
                  {
                    style: row,
                    key: field,
                    onSubmit: (e) => {
                      e.preventDefault()
                      run('personal', { id: x.id, field, value: new FormData(e.currentTarget).get('value') })
                      e.currentTarget.reset()
                    },
                  },
                  h('input', { name: 'value', type: 'password', placeholder: field, required: true }),
                  button('保存'),
                ),
              ),
          )
        }),
      )
    }
    return {
      inject: ['slots'],
      apply(ctx) {
        const slot = (name, options, component) =>
          ctx.slots.inject(name, () => ctx.slots.register({ name, ...options }, component))
        slot('shell.overlay', { id: 'onepanel-login' }, Login)
        slot('settings.section', { id: 'onepanel', order: 5, label: () => '企业设置' }, Settings)
        slot('settings.models.footer', { id: 'onepanel-managed-models' }, ManagedModels)
        // DSH renders the lowest priority for each main panel key. Keep its sidebar and Host services.
        slot('main', { key: 'plugins', priority: -1 }, Catalog)
      },
    }
  },
})
