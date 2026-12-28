// Only the host contacts plugins. Never render provider-supplied HTML.
async function arcaneBotProfiles() {
    const data = await ArcaneUI.request('/api/bots');
    if (!Array.isArray(data)) throw new Error('无法读取 AI 列表');
    return data;
}
