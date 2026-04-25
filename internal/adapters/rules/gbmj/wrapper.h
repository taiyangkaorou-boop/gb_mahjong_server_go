#ifndef GBMJ_WRAPPER_H
#define GBMJ_WRAPPER_H

#ifdef __cplusplus
extern "C" {
#endif

// gbmj_judge_hu 基于 GB-Mahjong 判断当前 14 张牌是否构成和牌。
int gbmj_judge_hu(const char *hand_string, int *out_can_hu, char **out_error);

// gbmj_calc_ting 基于 GB-Mahjong 计算当前 13 张手牌的听牌集合。
int gbmj_calc_ting(const char *hand_string, int *out_tiles, int max_tiles, int *out_count, char **out_error);

// gbmj_count_fan 基于 GB-Mahjong 计算当前和牌的总番数，并返回简要番型摘要。
int gbmj_count_fan(const char *hand_string, int *out_total_fan, char **out_summary, char **out_error);

// gbmj_free_string 释放由 wrapper 内部分配的错误或摘要字符串。
void gbmj_free_string(char *value);

#ifdef __cplusplus
}
#endif

#endif
