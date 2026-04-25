#include "wrapper.h"

#include <cstdlib>
#include <cstring>
#include <sstream>
#include <string>
#include <vector>

#include "../../../../third_party/GB-Mahjong/mahjong/fan.h"
#include "../../../../third_party/GB-Mahjong/mahjong/handtiles.h"
#include "../../../../third_party/GB-Mahjong/mahjong/tile.h"

namespace {

char *dup_string(const std::string &value) {
    char *buffer = static_cast<char *>(std::malloc(value.size() + 1));
    if (buffer == nullptr) {
        return nullptr;
    }
    std::memcpy(buffer, value.c_str(), value.size() + 1);
    return buffer;
}

int parse_hand(const char *hand_string, mahjong::Handtiles &handtiles, char **out_error) {
    if (hand_string == nullptr) {
        if (out_error != nullptr) {
            *out_error = dup_string("hand string is null");
        }
        return -1;
    }
    int ret = handtiles.StringToHandtiles(hand_string);
    if (ret != 0) {
        if (out_error != nullptr) {
            *out_error = dup_string("failed to parse GB-Mahjong hand string");
        }
        return -1;
    }
    return 0;
}

} // namespace

int gbmj_judge_hu(const char *hand_string, int *out_can_hu, char **out_error) {
    if (out_error != nullptr) {
        *out_error = nullptr;
    }
    if (out_can_hu == nullptr) {
        if (out_error != nullptr) {
            *out_error = dup_string("out_can_hu is null");
        }
        return -1;
    }

    mahjong::Handtiles handtiles;
    if (parse_hand(hand_string, handtiles, out_error) != 0) {
        return -1;
    }

    mahjong::Fan fan;
    *out_can_hu = fan.JudgeHu(handtiles) ? 1 : 0;
    return 0;
}

int gbmj_calc_ting(const char *hand_string, int *out_tiles, int max_tiles, int *out_count, char **out_error) {
    if (out_error != nullptr) {
        *out_error = nullptr;
    }
    if (out_tiles == nullptr || out_count == nullptr) {
        if (out_error != nullptr) {
            *out_error = dup_string("ting output buffer is null");
        }
        return -1;
    }

    mahjong::Handtiles handtiles;
    if (parse_hand(hand_string, handtiles, out_error) != 0) {
        return -1;
    }

    mahjong::Fan fan;
    std::vector<mahjong::Tile> ting = fan.CalcTing(handtiles);
    if (static_cast<int>(ting.size()) > max_tiles) {
        if (out_error != nullptr) {
            *out_error = dup_string("ting output buffer is too small");
        }
        return -1;
    }

    *out_count = static_cast<int>(ting.size());
    for (int i = 0; i < *out_count; ++i) {
        out_tiles[i] = ting[static_cast<size_t>(i)].GetId();
    }
    return 0;
}

int gbmj_count_fan(const char *hand_string, int *out_total_fan, char **out_summary, char **out_error) {
    if (out_error != nullptr) {
        *out_error = nullptr;
    }
    if (out_total_fan == nullptr || out_summary == nullptr) {
        if (out_error != nullptr) {
            *out_error = dup_string("fan output pointer is null");
        }
        return -1;
    }

    mahjong::Handtiles handtiles;
    if (parse_hand(hand_string, handtiles, out_error) != 0) {
        return -1;
    }

    mahjong::Fan fan;
    fan.CountFan(handtiles);
    *out_total_fan = fan.tot_fan_res;

    std::ostringstream summary;
    bool first = true;
    for (int i = 1; i < mahjong::FAN_SIZE; ++i) {
        if (fan.fan_table_res[i].empty()) {
            continue;
        }
        if (!first) {
            summary << ", ";
        }
        first = false;
        summary << mahjong::FAN_NAME[i] << "x" << fan.fan_table_res[i].size();
    }
    *out_summary = dup_string(summary.str());
    return 0;
}

void gbmj_free_string(char *value) {
    if (value != nullptr) {
        std::free(value);
    }
}

#include "../../../../third_party/GB-Mahjong/mahjong/pack.cpp"
#include "../../../../third_party/GB-Mahjong/mahjong/tile.cpp"
#include "../../../../third_party/GB-Mahjong/mahjong/handtiles.cpp"
#include "../../../../third_party/GB-Mahjong/mahjong/fan.cpp"
#include "../../../../third_party/GB-Mahjong/console/console.cpp"
#include "../../../../third_party/GB-Mahjong/console/print.cpp"
