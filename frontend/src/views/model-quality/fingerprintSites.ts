// fingerprintSites.ts records discovery links and their known integration boundaries.
// A directory entry establishes a destination, not detection accuracy or an API
// contract. Primary-page reviews and secondary-directory listings remain distinct,
// while paid API access always requires separate credentials and explicit consent.

// FingerprintSite describes a link without storing credentials or generating authenticated URLs.
export interface FingerprintSite {
  name: string // Published tool name.
  url: string // Public HTTPS destination.
  mode: 'manual' | 'direct' | 'hosted' | 'source' | 'listed' // Documented interaction category.
  review: 'primary' | 'directory' | 'search' // Evidence source category.
  note?:
    | 'reference'
    | 'sampleReferences'
    | 'privateReferences'
    | 'paidApi'
    | 'thirdPartyKey'
    | 'retainedKey'
    | 'localOnly'
    | 'accessLimited' // Integration disclosure key.
  docs?: string // Public API documentation.
}

// fingerprintSites separates primary documentation from discovery-only links; no entry enables automatic credential forwarding to another website.
export const fingerprintSites: FingerprintSite[] = [
  {
    name: 'APIvs · GoAIHop',
    url: 'https://apivs.si/tools/fingerprint',
    mode: 'hosted',
    review: 'primary',
    note: 'thirdPartyKey',
  },
  {
    name: 'AI Downgrade',
    url: 'https://aidowngrade.com/',
    mode: 'manual',
    review: 'primary',
    note: 'localOnly',
  },
  {
    name: 'ModelTrace',
    url: 'https://github.com/xqy2006/ModelTrace',
    mode: 'source',
    review: 'primary',
    note: 'reference',
  },
  {
    name: 'ToSea / llm-fingerprint-detector',
    url: 'https://github.com/ToseaAI/llm-fingerprint-detector',
    mode: 'source',
    review: 'primary',
    note: 'sampleReferences',
  },
  {
    name: 'ModelSleuth / 模型照妖镜',
    url: 'https://github.com/cenji630/ModelSleuth',
    mode: 'source',
    review: 'primary',
    note: 'privateReferences',
  },
  {
    name: 'LM Fingerprint Detector',
    url: 'https://lm.ikale.io/',
    mode: 'manual',
    review: 'primary',
  },
  {
    name: 'logitping',
    url: 'https://logitping.com/',
    mode: 'manual',
    review: 'primary',
  },
  {
    name: '维渡 AI',
    url: 'https://www.veridrop.cn/check/trace',
    mode: 'direct',
    review: 'primary',
    note: 'localOnly',
  },
  {
    name: 'Aabao.AI',
    url: 'https://www.aabao.ai/modeltrace/',
    mode: 'direct',
    review: 'primary',
    note: 'localOnly',
  },
  {
    name: 'ModelTool',
    url: 'https://www.modeltool.cn/trace.html',
    mode: 'manual',
    review: 'primary',
    note: 'thirdPartyKey',
  },
  {
    name: 'CCTest',
    url: 'https://cctest.ai/zh/fingerprint',
    mode: 'hosted',
    review: 'primary',
    note: 'paidApi',
    docs: 'https://cctest.ai/docs',
  },
  {
    name: 'TestLLM',
    url: 'https://testllm.ai/',
    mode: 'hosted',
    review: 'primary',
    note: 'thirdPartyKey',
  },
  {
    name: 'BazaarLink',
    url: 'https://bazaarlink.ai/zh-CN/probe',
    mode: 'hosted',
    review: 'primary',
    note: 'thirdPartyKey',
  },
  {
    name: 'ModelBank',
    url: 'https://modelbank.ai/zh/verify',
    mode: 'manual',
    review: 'primary',
    note: 'thirdPartyKey',
  },
  {
    name: 'BiWu',
    url: 'https://biwu.ai/api-transit/detector',
    mode: 'hosted',
    review: 'primary',
    note: 'thirdPartyKey',
  },
  {
    name: '模型价格速查',
    url: 'https://www.qust.ltd/verify',
    mode: 'direct',
    review: 'primary',
    note: 'localOnly',
  },
  {
    name: 'KrE80r / llm-fingerprinting',
    url: 'https://github.com/KrE80r/llm-fingerprinting',
    mode: 'source',
    review: 'directory',
  },
  { name: 'xlfp', url: 'https://github.com/tyk-swe/xlfp', mode: 'source', review: 'directory' },
  {
    name: 'Henry / LLM-Fingerprinter',
    url: 'https://github.com/henry3260/LLM-Fingerprinter',
    mode: 'source',
    review: 'directory',
  },
  {
    name: 'Dreamor / llm-fingerprint',
    url: 'https://github.com/dreamor/llm-fingerprint',
    mode: 'source',
    review: 'directory',
  },
  { name: 'cocodot', url: 'https://cocodot.co/probe', mode: 'listed', review: 'directory' },
  { name: '甄选', url: 'https://www.findbestapi.com/check/', mode: 'listed', review: 'directory' },
  { name: '地心', url: 'https://www.dxnt.com/check', mode: 'listed', review: 'directory' },
  { name: '15code', url: 'https://verify.15code.com/', mode: 'listed', review: 'directory' },
  { name: 'DeeDee', url: 'https://pulse.deedee.tech/probe', mode: 'listed', review: 'directory' },
  { name: 'llm-id', url: 'https://llm-id.sh/', mode: 'listed', review: 'directory' },
  { name: '中转检测', url: 'https://zhongzhuanjiance.com/', mode: 'listed', review: 'directory' },
  { name: '掺水检测', url: 'https://chanshui.dev/', mode: 'listed', review: 'directory' },
  { name: 'CheckModel', url: 'https://checkmodel.online/', mode: 'listed', review: 'directory' },
  { name: 'TTCat', url: 'https://ttcat.top/check', mode: 'listed', review: 'directory' },
  { name: 'OKTest', url: 'https://oktest.ai/zh', mode: 'listed', review: 'directory' },
  { name: 'ZTest', url: 'https://ztest.ai/', mode: 'listed', review: 'directory' },
  { name: 'ModelVerify', url: 'https://modelverify.ai/en', mode: 'listed', review: 'directory' },
  {
    name: 'Is Your AI Model Real',
    url: 'https://isyouraimodelreal.com/',
    mode: 'listed',
    review: 'directory',
  },
  { name: 'TP Trust', url: 'https://token.tpeol.com/', mode: 'listed', review: 'directory' },
  {
    name: 'TokenScan',
    url: 'https://tokenscanai.com/tools/model-fingerprint',
    mode: 'listed',
    review: 'directory',
  },
  {
    name: 'Pelican Watch',
    url: 'https://manxue.facingagi.com/',
    mode: 'listed',
    review: 'directory',
    note: 'retainedKey',
  },
  {
    name: 'ToSea',
    url: 'https://tosea.ai/zh/free-tools/llm-api-fingerprint-checker',
    mode: 'listed',
    review: 'directory',
  },
  {
    name: 'Awaara',
    url: 'https://lab.awaara.cn/zh/model-fingerprint/',
    mode: 'manual',
    review: 'primary',
  },
  {
    name: 'ModelCheck Hub',
    url: 'https://modelcheck.kuai.best/',
    mode: 'listed',
    review: 'primary',
  },
  {
    name: 'ModelDial',
    url: 'https://modeldial.com/model-detector',
    mode: 'listed',
    review: 'directory',
  },
  { name: 'Meow LLM Detector', url: 'https://meowllm.top/', mode: 'listed', review: 'directory' },
]
