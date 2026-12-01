/* Device-local Whisper tuning; no learning records or remote requests. */
(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const slider = $('transcriptionPerformanceLevel');
  if (!slider) return;
  let config, controller, busy = false;
  const result = $('transcriptionPerformanceResult');
  function lock(value) {
    busy = value;
    slider.disabled = value || !config?.samples?.length;
    $('benchmarkTranscription').disabled = value || !config;
    $('resetTranscriptionPerformance').disabled = value || !config;
    $('cancelTranscriptionBenchmark').classList.toggle('hidden', !controller);
  }
  function choice(index) {
    const sample = config.samples[index];
    if (!sample) return;
    const base = config.samples[0].milliseconds;
    $('transcriptionPerformanceChoice').textContent = `档位 ${index + 1} / ${config.samples.length} · ${sample.threads} 线程 · 测试平均 ${(sample.milliseconds / 1000).toFixed(1)} 秒${index ? `（较最低档耗时减少约 ${(100 * (1 - sample.milliseconds / base)).toFixed(0)}%）` : ''}`;
    slider.setAttribute('aria-valuetext', $('transcriptionPerformanceChoice').textContent);
  }
  function render(value) {
    config = value;
    const samples = value.samples || [];
    slider.max = String(Math.max(0, samples.length - 1));
    const index = samples.findIndex(s => s.threads === value.threads);
    slider.value = String(Math.max(0, index));
    $('transcriptionPerformanceInfo').textContent = `本机 ${value.logicalProcessors} 个逻辑处理器；当前使用 ${value.threads} 线程。${value.calibrated ? `测速时间：${new Date(value.testedAt).toLocaleString()}。` : '当前为兼容默认值，尚未测速。'}`;
    if (samples.length) choice(Math.max(0, index));
    else $('transcriptionPerformanceChoice').textContent = '完成测速后可调整档位。';
    if (samples.length && index < 0) $('transcriptionPerformanceChoice').textContent = '当前使用兼容默认值；移动滑块可启用已测速档位。';
    lock(busy);
  }
  async function request(method, path, body, signal) {
    const response = await fetch(`/api/transcription/${path}`, {method, signal, cache:'no-store', headers:{'Content-Type':'application/json'}, ...(body ? {body:JSON.stringify(body)} : {})});
    let value;
    try { value = await response.json(); } catch { throw new Error('本地服务响应异常，请重新启动学习中心'); }
    if (!response.ok) throw new Error(value.error || '本地性能设置失败');
    return value;
  }
  slider.addEventListener('input', () => { if (config) choice(Number(slider.value)); });
  slider.addEventListener('change', async () => {
    const previous = config;
    const threads = config?.samples?.[Number(slider.value)]?.threads;
    if (!threads || busy) return;
    lock(true); result.textContent = '正在保存……';
    try { render(await request('PUT','performance',{threads})); result.textContent = '已保存到本机，下次转写生效。'; }
    catch (error) { render(previous); result.textContent = `保存失败：${error.message}`; }
    finally { lock(false); }
  });
  $('resetTranscriptionPerformance').addEventListener('click', async () => {
    lock(true);
    try { render(await request('PUT','performance',{threads:0})); result.textContent = '已恢复兼容默认值，下次转写生效；测速结果保留。'; }
    catch (error) { result.textContent = error.message; }
    finally { lock(false); }
  });
  $('benchmarkTranscription').addEventListener('click', async () => {
    if (busy) return;
    controller = new AbortController(); lock(true);
    const started = Date.now();
    const showElapsed = () => { result.textContent = `正在本机测速：预热模型，并对多个线程配置各测试两次，可能需要数分钟。已用时 ${Math.floor((Date.now() - started) / 1000)} 秒；可取消，现有练习记录不会改变。`; };
    showElapsed();
    const elapsedTimer = setInterval(showElapsed, 1000);
    try { const measured = await request('POST','benchmark',null,controller.signal); clearInterval(elapsedTimer); render(measured); result.textContent = config.samples.length > 1 ? '测速完成，已保存并启用实测最快档；可向左降低资源占用。' : '测速完成，仅有一个有效档位，已启用；更多线程未测得明显提速。'; }
    catch (error) { clearInterval(elapsedTimer); result.textContent = error.name === 'AbortError' ? '已取消测速，正在核对本机原设置……' : `测速失败：${error.message}。原设置保留。`; }
    finally {
      clearInterval(elapsedTimer);
      controller = null;
      // Re-read canonical disk state, including a cancel racing with completion.
      try { render(await request('GET','performance')); } catch { /* keep last known config */ }
      if (result.textContent.startsWith('已取消测速')) result.textContent = '测速已停止；当前生效设置见上方。';
      lock(false);
    }
  });
  $('cancelTranscriptionBenchmark').addEventListener('click', () => {controller?.abort();});
  request('GET','performance').then(render).catch(error => {
    $('transcriptionPerformanceInfo').textContent = `性能设置不可用：${error.message}。请从新版启动程序打开。`;
    lock(false);
  });
})();
