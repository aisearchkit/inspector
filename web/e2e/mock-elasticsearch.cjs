const http = require('node:http');
let status = 'green';
const send = (res, body, code = 200) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(body)); };
const indices = [
  { health: 'green', status: 'open', index: 'logs-2026.12', uuid: 'logs-uuid', pri: '6', rep: '1', 'docs.count': '125000', 'docs.deleted': '1200', 'store.size': '5368709120', 'pri.store.size': '2684354560' },
  { health: 'green', status: 'open', index: 'metrics-large', uuid: 'large-uuid', pri: '12', rep: '1', 'docs.count': '250000000', 'docs.deleted': '900000', 'store.size': '912680550400', 'pri.store.size': '456340275200' },
  { health: 'yellow', status: 'open', index: 'orders-unassigned', uuid: 'orders-uuid', pri: '3', rep: '1', 'docs.count': '25000', 'docs.deleted': '0', 'store.size': '1073741824', 'pri.store.size': '536870912' },
  { health: 'green', status: 'open', index: 'empty-index', uuid: 'empty-uuid', pri: '1', rep: '0', 'docs.count': '0', 'docs.deleted': '0', 'store.size': '0b', 'pri.store.size': '0b' },
];
const shards = [];
for (const row of indices) for (let n = 0; n < Number(row.pri); n++) {
  const unassigned = row.index === 'orders-unassigned' && n === 2;
  shards.push({ index: row.index, shard: String(n), prirep: 'p', state: unassigned ? 'UNASSIGNED' : 'STARTED', docs: row['docs.count'], store: row['store.size'], ip: unassigned ? '' : '127.0.0.1', node: unassigned ? '' : 'mock-node-1', 'unassigned.reason': unassigned ? 'NODE_LEFT' : '' });
  if (Number(row.rep) && !unassigned) shards.push({ index: row.index, shard: String(n), prirep: 'r', state: 'STARTED', docs: row['docs.count'], store: row['store.size'], ip: '127.0.0.2', node: 'mock-node-2' });
}
const server = http.createServer((req, res) => {
  const url = new URL(req.url, 'http://localhost');
  if (url.pathname === '/__mock/status' && req.method === 'POST') { let raw=''; req.on('data', c=>raw+=c); req.on('end',()=>{ try { status=JSON.parse(raw).status; send(res,{status}); } catch { send(res,{error:'invalid json'},400); } }); return; }
  if (req.headers.authorization && !req.headers.authorization.startsWith('Basic ')) return send(res,{error:{type:'security_exception',reason:'bad auth'}},401);
  if (url.pathname === '/') return send(res,{name:'mock-node-1',cluster_name:'inspect-e2e-cluster',cluster_uuid:'mock-cluster-uuid',version:{number:'8.15.0',build_flavor:'default',build_type:'docker',lucene_version:'9.11.1'},tagline:'You Know, for Search'});
  if (url.pathname === '/_cluster/health') return send(res,{cluster_name:'inspect-e2e-cluster',status, timed_out:false,number_of_nodes:2,number_of_data_nodes:2,active_primary_shards:status==='red'?3:22,active_shards:status==='red'?4:42,relocating_shards:0,initializing_shards:0,unassigned_shards:status==='green'?0:status==='yellow'?1:4,delayed_unassigned_shards:0,number_of_pending_tasks:0,number_of_in_flight_fetch:0,task_max_waiting_in_queue_millis:0,active_shards_percent_as_number:status==='green'?100:status==='yellow'?97.6:50});
  if (url.pathname === '/_cluster/stats') return send(res,{cluster_name:'inspect-e2e-cluster',nodes:{count:{total:2,data:2},versions:['8.15.0']},indices:{count:4,docs:{count:250150000,deleted:901200},store:{size_in_bytes:920000000000},shards:{total:42,primaries:22,replication:0.9}}});
  if (url.pathname === '/_cat/indices') return send(res,indices);
  if (url.pathname === '/*/_mapping' || url.pathname === '/_all/_mapping') return send(res,Object.fromEntries(indices.map(i=>[i.index,{mappings:{properties:{'@timestamp':{type:'date'},message:{type:'text',fields:{keyword:{type:'keyword'}}},level:{type:'keyword'},host:{type:'keyword'},bytes:{type:'long'}}}}])));
  if (url.pathname.endsWith('/_mapping')) { const name=decodeURIComponent(url.pathname.split('/')[1]); return send(res,{[name]:{mappings:{properties:{'@timestamp':{type:'date'},message:{type:'text'},level:{type:'keyword'}}}}}); }
  if (url.pathname.endsWith('/_settings')) return send(res,{[url.pathname.split('/')[1]]:{settings:{index:{number_of_shards:'3',number_of_replicas:'1',refresh_interval:'1s'}}}});
  if (url.pathname === '/_cat/shards') return send(res,shards);
  if (url.pathname.startsWith('/_nodes/stats')) return send(res,{_nodes:{total:2,successful:2,failed:0},cluster_name:'inspect-e2e-cluster',nodes:{'node-a':{name:'mock-node-1',ip:'127.0.0.1',roles:['data','master'],os:{cpu:{percent:22}},jvm:{mem:{heap_used_percent:42,heap_max_in_bytes:8589934592,heap_used_in_bytes:3600000000}},thread_pool:{write:{queue:3,active:2,rejected:1,threads:8}},fs:{total:{total_in_bytes:1000000000000,available_in_bytes:500000000000}}},'node-b':{name:'mock-node-2',ip:'127.0.0.2',roles:['data'],os:{cpu:{percent:18}},jvm:{mem:{heap_used_percent:35,heap_max_in_bytes:8589934592,heap_used_in_bytes:3000000000}},thread_pool:{write:{queue:1,active:1,rejected:0,threads:8}},fs:{total:{total_in_bytes:1000000000000,available_in_bytes:600000000000}}}}});
  if (url.pathname === '/_cat/recovery') return send(res,[{index:'logs-2026.12',shard:'0',stage:'index',type:'peer',source_node:'mock-node-2',target_node:'mock-node-1',files_percent:'100.0%',bytes_percent:'75.0%',translog_percent:'25.0%'}]);
  if (url.pathname === '/_cluster/settings') return send(res,{persistent:{},transient:{}});
  return send(res,{error:{type:'not_found',reason:`mock endpoint ${url.pathname} not implemented`}},404);
});
server.listen(Number(process.env.MOCK_ES_PORT || 19200),'127.0.0.1',()=>console.log('Mock Elasticsearch listening on 127.0.0.1:19200'));
