import http from 'k6/http';
import { Counter, Trend } from 'k6/metrics';

const baseUrl = (__ENV.BASE_URL || 'http://localhost:9081').replace(/\/+$/, '');
const summaryFile = __ENV.SUMMARY_FILE || 'perf/results/summary.json';
const chatCount = parseIntEnv('CHAT_COUNT', 1000);
const chatIdStart = parseIntEnv('CHAT_ID_START', 1);
const vus = parseIntEnv('VUS', 8);
const getsPerMutation = parseIntEnv('GETS_PER_MUTATION', 100);
const mutationPoolSize = parseIntEnv('MUTATION_POOL_SIZE', 16);
const requestTimeout = __ENV.REQUEST_TIMEOUT || '5s';
const rampUp = __ENV.RAMP_UP || '1m';
const stageDuration = __ENV.STAGE_DURATION || '5m';
const mode = __ENV.MODE || 'unknown';

const getLinksDuration = new Trend('get_links_duration', true);
const postLinksDuration = new Trend('post_links_duration', true);
const deleteLinksDuration = new Trend('delete_links_duration', true);

const getLinksCalls = new Counter('get_links_calls');
const postLinksCalls = new Counter('post_links_calls');
const deleteLinksCalls = new Counter('delete_links_calls');

const getLinksStatus200 = new Counter('get_links_status_200');
const getLinksStatus400 = new Counter('get_links_status_400');
const getLinksStatus404 = new Counter('get_links_status_404');
const getLinksStatus409 = new Counter('get_links_status_409');
const getLinksStatus429 = new Counter('get_links_status_429');
const getLinksStatus500 = new Counter('get_links_status_500');
const getLinksStatus502504 = new Counter('get_links_status_502_504');
const getLinksOtherErrors = new Counter('get_links_other_errors');

const postLinksStatus200 = new Counter('post_links_status_200');
const postLinksStatus400 = new Counter('post_links_status_400');
const postLinksStatus404 = new Counter('post_links_status_404');
const postLinksStatus409 = new Counter('post_links_status_409');
const postLinksStatus429 = new Counter('post_links_status_429');
const postLinksStatus500 = new Counter('post_links_status_500');
const postLinksStatus502504 = new Counter('post_links_status_502_504');
const postLinksOtherErrors = new Counter('post_links_other_errors');

const deleteLinksStatus200 = new Counter('delete_links_status_200');
const deleteLinksStatus400 = new Counter('delete_links_status_400');
const deleteLinksStatus404 = new Counter('delete_links_status_404');
const deleteLinksStatus409 = new Counter('delete_links_status_409');
const deleteLinksStatus429 = new Counter('delete_links_status_429');
const deleteLinksStatus500 = new Counter('delete_links_status_500');
const deleteLinksStatus502504 = new Counter('delete_links_status_502_504');
const deleteLinksOtherErrors = new Counter('delete_links_other_errors');

let mutationCursor = 0;
const activeMutationUrls = new Set();

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'],
  scenarios: {
    links_workload: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: rampUp, target: vus },
        { duration: stageDuration, target: vus },
        { duration: '30s', target: 0 },
      ],
      gracefulRampDown: '10s',
    },
  },
};

export default function () {
  const iteration = __ITER + 1;
  const chatId = chatIdForIteration(__VU, iteration);

  if (iteration % (getsPerMutation + 1) === 0) {
    mutateLinks(chatId);
    return;
  }

  getLinks(chatId);
}

export function handleSummary(data) {
  const sortedSummary = sortObjectKeys(data);

  return {
    [summaryFile]: JSON.stringify(
      {
        generated_at: new Date().toISOString(),
        mode,
        config: {
          base_url: baseUrl,
          chat_count: chatCount,
          chat_id_start: chatIdStart,
          vus,
          gets_per_mutation: getsPerMutation,
          mutation_pool_size: mutationPoolSize,
          request_timeout: requestTimeout,
          ramp_up: rampUp,
          stage_duration: stageDuration,
        },
        summary: sortedSummary,
      },
      null,
      2,
    ),
    stdout: `k6 summary written to ${summaryFile}\n`,
  };
}

function getLinks(chatId) {
  const response = http.get(`${baseUrl}/links`, requestParams(chatId, 'get_links'));
  getLinksCalls.add(1);
  getLinksDuration.add(response.timings.duration);
  recordStatus(response.status, {
    status200: getLinksStatus200,
    status400: getLinksStatus400,
    status404: getLinksStatus404,
    status409: getLinksStatus409,
    status429: getLinksStatus429,
    status500: getLinksStatus500,
    status502504: getLinksStatus502504,
    other: getLinksOtherErrors,
  });
}

function mutateLinks(chatId) {
  const mutationId = mutationCursor % mutationPoolSize;
  mutationCursor += 1;

  const linkUrl = mutationLinkUrl(chatId, mutationId);
  if (activeMutationUrls.has(linkUrl)) {
    const response = http.del(
      `${baseUrl}/links`,
      JSON.stringify({ link: linkUrl }),
      requestParams(chatId, 'delete_links'),
    );
    deleteLinksCalls.add(1);
    deleteLinksDuration.add(response.timings.duration);
    recordStatus(response.status, {
      status200: deleteLinksStatus200,
      status400: deleteLinksStatus400,
      status404: deleteLinksStatus404,
      status409: deleteLinksStatus409,
      status429: deleteLinksStatus429,
      status500: deleteLinksStatus500,
      status502504: deleteLinksStatus502504,
      other: deleteLinksOtherErrors,
    });

    if (response.status === 200) {
      activeMutationUrls.delete(linkUrl);
    }

    return;
  }

  const response = http.post(
    `${baseUrl}/links`,
    JSON.stringify({
      link: linkUrl,
      tags: ['loadtest', 'mutation'],
    }),
    requestParams(chatId, 'post_links'),
  );
  postLinksCalls.add(1);
  postLinksDuration.add(response.timings.duration);
  recordStatus(response.status, {
    status200: postLinksStatus200,
    status400: postLinksStatus400,
    status404: postLinksStatus404,
    status409: postLinksStatus409,
    status429: postLinksStatus429,
    status500: postLinksStatus500,
    status502504: postLinksStatus502504,
    other: postLinksOtherErrors,
  });

  if (response.status === 200) {
    activeMutationUrls.add(linkUrl);
  }
}

function requestParams(chatId, name) {
  return {
    headers: {
      'Content-Type': 'application/json',
      'Tg-Chat-Id': String(chatId),
    },
    timeout: requestTimeout,
    tags: { name },
  };
}

function recordStatus(status, counters) {
  if (status === 200) {
    counters.status200.add(1);
    return;
  }

  if (status === 400) {
    counters.status400.add(1);
    return;
  }

  if (status === 404) {
    counters.status404.add(1);
    return;
  }

  if (status === 409) {
    counters.status409.add(1);
    return;
  }

  if (status === 429) {
    counters.status429.add(1);
    return;
  }

  if (status === 500) {
    counters.status500.add(1);
    return;
  }

  if (status === 502 || status === 504) {
    counters.status502504.add(1);
    return;
  }

  counters.other.add(1);
}

function chatIdForIteration(vu, iteration) {
  return chatIdStart + ((vu - 1 + iteration - 1) % chatCount);
}

function mutationLinkUrl(chatId, mutationId) {
  return `https://github.com/loadtest-mutation-${String(chatId).padStart(6, '0')}/repo-${String(mutationId).padStart(6, '0')}`;
}

function parseIntEnv(name, fallback) {
  const value = __ENV[name];
  if (!value) {
    return fallback;
  }

  const parsed = parseInt(value, 10);
  if (Number.isNaN(parsed)) {
    return fallback;
  }

  return parsed;
}

function sortObjectKeys(value) {
  if (Array.isArray(value)) {
    return value.map(sortObjectKeys);
  }

  if (value === null || typeof value !== 'object') {
    return value;
  }

  const sorted = {};
  for (const key of Object.keys(value).sort()) {
    sorted[key] = sortObjectKeys(value[key]);
  }

  return sorted;
}
