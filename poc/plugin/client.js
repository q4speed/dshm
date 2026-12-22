// Prebuilt DSH browser module for the pinned release.
window.__ModuleLoader__.load({
  id: 'dshm-client',
  factory(require) {
    const {createElement:h, useState, useEffect} = require('react')
    function Market() {
      const [items, set] = useState([])
      const [status, notify] = useState('正在读取企业市场…')
      async function refresh(input) {
        try {
          const res = await fetch('/dshm/market', input && {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(input)})
          if (res.status === 401) return location.replace('/dshm/login')
          if (!res.ok) throw Error('管理服务暂不可用')
          set(await res.json())
          notify('')
        } catch (e) { notify(e.message) }
      }
      useEffect(() => { void refresh() }, [])
      return h('section',{style:{padding:'36px',overflow:'auto',maxWidth:'830px',width:'100%',margin:'0 auto'}},
        h('h1',{style:{fontSize:24}}, '企业私有市场'),
        h('p',{style:{opacity:.7,margin:'12px 0 24px'}}, '当前账号 demo · 仅展示管理端提供的扩展'),
        items.map(({id,name,versions,installed}) => {
          const action = (text,version) => h('button', {style:{cursor:'pointer',padding:'7px 13px',border:'1px solid #8999ab66',borderRadius:7},
            onClick:()=>refresh({id,version,action:version?'install':'remove'})},text)
          return h('div',{key:id,style:{display:'flex',gap:14,alignItems:'center',padding:'20px 0',borderTop:'1px solid #8999ab44'}},
            h('strong',{style:{flex:1}}, name),h('span',null,installed || '未安装'),
            installed ? installed !== versions.at(-1) && action('升级',versions.at(-1)) : action('安装', versions[0]),
            installed && action('卸载'))
        }),h('p',null,status))
    }
    return {inject:['slots'],apply(ctx) {
      ctx.slots.inject('sidebar.panellist', () => ctx.slots.register({
        name:'sidebar.panellist',id:'enterprise',order:-2,label:()=> '企业市场',
      }, () => h('span',{'aria-label':'企业市场图标'},'▤')))
      ctx.slots.inject('main', () => ctx.slots.register({name:'main',key:'enterprise'}, Market))
      ctx.slots.inject('sidebar.brand.name', () => ctx.slots.register({name:'sidebar.brand.name'}, () => h('b',null,'企业工作台')))
    }}
  },
})
