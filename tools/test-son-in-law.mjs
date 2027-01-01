#!/usr/bin/env node
// 女儿配偶「入赘 / 女婿」标记的公共口径单测（utils/sonInLaw.js）。
// 用法：node tools/test-son-in-law.mjs
import {
  SON_IN_LAW_OPTIONS, normalizeSonInLawType, sonInLawLabel, sonInLawSuffix, spouseTagSuffix, spouseTypeText,
  daughterSpouseLabel, spouseDisplayType, spouseMaritalSuffix
} from '../frontend/src/utils/sonInLaw.js'

let fail = 0
const eq = (got, want, msg) => {
  const ok = JSON.stringify(got) === JSON.stringify(want)
  console.log((ok ? '✅ ' : '❌ ') + msg + (ok ? '' : `  got=${JSON.stringify(got)} want=${JSON.stringify(want)}`))
  if (!ok) fail++
}

// ① 归一：认 女婿/入赘/招赘/嫖赘/由聘子（含繁体/别名）；空与未知值 → ''
eq(SON_IN_LAW_OPTIONS.map(o => o.value), ['女婿', '入赘', '招赘', '嫖赘', '由聘子'], '录入选项 = 普通出嫁/入赘/招赘/嫖赘/由聘子（另有未标=空）')
eq(normalizeSonInLawType(''), '', '空 → 空（老数据）')
eq(normalizeSonInLawType(null), '', 'null → 空')
eq(normalizeSonInLawType('入赘'), '入赘', '入赘 → 入赘')
eq(normalizeSonInLawType('入贅'), '入赘', '繁体入贅 → 入赘')
eq(normalizeSonInLawType('赘婿'), '入赘', '赘婿 → 入赘（别名归一）')
eq(normalizeSonInLawType('招赘'), '招赘', '招赘 → 招赘（不改姓，不再并入入赘）')
eq(normalizeSonInLawType('招贅'), '招赘', '繁体招贅 → 招赘')
eq(normalizeSonInLawType('嫖赘'), '嫖赘', '嫖赘 → 嫖赘（图上用字）')
eq(normalizeSonInLawType('续赘'), '嫖赘', '续赘 → 嫖赘（别名归一）')
eq(normalizeSonInLawType('由聘子'), '由聘子', '由聘子 → 由聘子')
eq(normalizeSonInLawType('普通出嫁'), '女婿', '普通出嫁 → 女婿（老值）')
eq(normalizeSonInLawType('適'), '女婿', '適 → 女婿（普通出嫁）')
eq(normalizeSonInLawType('出赘'), '', '出赘不是女儿配偶类型 → 空')
eq(normalizeSonInLawType('女婿'), '女婿', '女婿 → 女婿')
eq(normalizeSonInLawType('非入赘'), '女婿', '非入赘 → 女婿')
eq(normalizeSonInLawType('随便写'), '', '未知值 → 空（不显示标签）')

// ② 显示：alt 字段名 son_in_law_type；老数据（无该字段/空）→ 空串（各视图与改前一致）
eq(sonInLawLabel({}), '', '老数据（无字段）→ 不显示')
eq(sonInLawLabel({ son_in_law_type: '' }), '', '老数据（空）→ 不显示')
eq(sonInLawLabel({ son_in_law_type: '入赘' }), '入赘', '入赘标签')
eq(sonInLawLabel({ son_in_law_type: '女婿' }), '女婿', '女婿标签')
eq(sonInLawLabel({ son_in_law_type: '招赘' }), '招赘', '招赘标签')
eq(sonInLawLabel({ son_in_law_type: '嫖赘' }), '嫖赘', '嫖赘标签')
eq(sonInLawLabel({ son_in_law_type: '由聘子' }), '由聘子', '由聘子标签')
eq(sonInLawSuffix({ son_in_law_type: '入赘' }), '（入赘）', '入赘括注')
eq(sonInLawSuffix({}), '', '未标无括注')

// ③ 与婚姻状态括注合并：入赘/女婿在前、婚姻状态在后；未标时逐字等于改前
eq(spouseTagSuffix({ son_in_law_type: '入赘' }, '卒'), '（入赘·卒）', '入赘 + 卒 → （入赘·卒）')
eq(spouseTagSuffix({ son_in_law_type: '女婿' }, ''), '（女婿）', '女婿 + 无卒 → （女婿）')
eq(spouseTagSuffix({}, '卒'), '（卒）', '未标 + 卒 → 与改前一致（卒）')
eq(spouseTagSuffix({}, ''), '', '未标 + 无括注 → 空（与改前一致）')
eq(spouseTypeText({ type: '正配', son_in_law_type: '入赘' }), '正配（入赘）', '正配 + 入赘')
eq(spouseTypeText({ type: '继配' }), '继配', '老数据继配 → 继配（改前一致）')
eq(spouseTypeText({ type: '继配' }, '配'), '继配', '有类型时不受 fallback 影响')
eq(spouseTypeText({}, '配'), '配', '无类型 → 配')

// ④ 女儿（女性成员，ownerGender=2）的配偶：隐藏 正配/继配/侧室，只显示 入赘/女婿（未标=女婿）
eq(daughterSpouseLabel({}), '女婿', '女儿配偶未标 → 女婿')
eq(daughterSpouseLabel({ son_in_law_type: '入赘' }), '入赘', '女儿配偶入赘 → 入赘')
eq(daughterSpouseLabel({ son_in_law_type: '女婿' }), '女婿', '女儿配偶女婿 → 女婿')
eq(daughterSpouseLabel({ son_in_law_type: '招赘' }), '招赘', '女儿配偶招赘 → 招赘')
eq(daughterSpouseLabel({ son_in_law_type: '嫖赘' }), '嫖赘', '女儿配偶嫖赘 → 嫖赘')
eq(daughterSpouseLabel({ son_in_law_type: '由聘子' }), '由聘子', '女儿配偶由聘子 → 由聘子')
eq(spouseDisplayType({ type: '正配' }, 2), '女婿', '女儿配偶 type=正配 未标 → 女婿（不再显示正配）')
eq(spouseDisplayType({ type: '继配' }, 2), '女婿', '老数据女儿配偶 type=继配 未标 → 女婿')
eq(spouseDisplayType({ type: '侧室', son_in_law_type: '入赘' }, 2), '入赘', '女儿配偶 入赘 覆盖老 type')
eq(spouseDisplayType({ type: '正配' }, 1), '正配', '儿子配偶仍显示正配')
eq(spouseDisplayType({ type: '继配' }, 1), '继配', '儿子配偶仍显示继配')
eq(spouseDisplayType({ type: '侧室' }, 1), '侧室', '儿子配偶仍显示侧室')
eq(spouseMaritalSuffix({}, '卒'), '（卒）', '婚姻状态括注只含婚姻状态')
eq(spouseTypeText({ type: '正配' }, '配', 2), '女婿', '女儿配偶（未标）名分文案 = 女婿')
eq(spouseTypeText({ type: '正配', son_in_law_type: '入赘' }, '配', 2), '入赘', '女儿配偶名分文案 = 入赘')
eq(spouseTypeText({ type: '正配', son_in_law_type: '入赘', death_gregorian: '1990' }, '配', 2), '入赘', '女儿配偶名分文案 = 入赘（PR #9 口径：视图内丧偶不出「（卒）」括注）')
eq(spouseTypeText({ type: '继配', son_in_law_type: '', death_gregorian: '1990' }, '配', 2), '女婿', '女儿配偶老数据继配 + 卒 → 女婿（视图内不出「（卒）」括注）')
eq(spouseTypeText({ type: '正配' }, '配', 1), '正配', '儿子配偶名分文案不变')

console.log(fail ? `\n❌ ${fail} 项失败` : '\n✅ 全部通过')
process.exit(fail ? 1 : 0)
